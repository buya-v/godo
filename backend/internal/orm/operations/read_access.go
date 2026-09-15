package operations

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/db/query"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/security"
)

// RequireReadable returns an AccessError when a read withheld records that
// exist: Read drops ids outside the caller's company scope, so a read of
// another company's record answered [] (or only the permitted rows of a mixed
// batch). The reference's read raises AccessError for the whole call instead,
// which is what an Odoo client expects to handle. Ids that do not exist at
// all are left to the caller's existing handling.
func RequireReadable(ctx context.Context, dbPool *db.Pool, model, table string, ids []int64, records []map[string]interface{}) error {
	returned := make(map[int64]bool, len(records))
	for _, record := range records {
		if id, ok := recordID(record); ok {
			returned[id] = true
		}
	}
	var withheld []int64
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if !returned[id] && !seen[id] {
			withheld = append(withheld, id)
		}
		seen[id] = true
	}
	if len(withheld) == 0 {
		return nil
	}
	existing, err := ExistingIDs(ctx, dbPool, table, withheld)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return accessDenied("you are not allowed to read %s records %v", model, existing)
	}
	return nil
}

// RequireRecordRules returns the reference's AccessError when any existing id
// in ids falls outside the record-rule domain the caller's groups grant for the
// model. Search, Count and ReadGroup already apply ir.rule through
// securityService.ApplyRecordRules, but Read, Write and Unlink by id did not,
// so a caller who knew an id could bypass a rule that hides it (SEC-002c). It
// applies the same rules to a single [('id', 'in', ids)] leaf and refuses the
// whole call when any existing record falls outside the result, matching the
// reference's AccessError. Ids that do not exist are left to the caller's
// existing MissingError handling, and the company scope is untouched: a
// cross-company id is still dropped by Read and reported by RequireReadable,
// not here.
func RequireRecordRules(ctx context.Context, dbPool *db.Pool, model, table string, ids []int64) error {
	service, ok := security.FromContext(ctx)
	if !ok || service == nil || security.IsSuperuser(ctx) {
		return nil
	}
	userID, _ := security.GetUserID(ctx)
	if userID <= 0 {
		return nil
	}

	// A model with no applicable rule for this caller cannot hide any record, so
	// skip the existence check and the rule evaluation entirely. The rules live
	// in memory (LoadRecordRules), so this costs no query; without it every
	// non-superuser Read/Write/Unlink paid two queries even on models that carry
	// no ir.rule at all.
	if !service.HasApplicableRecordRules(ctx, model, userID) {
		return nil
	}

	// Only existing records can violate a rule; a missing id is reported by the
	// caller's own not-found handling.
	existing, err := ExistingIDs(ctx, dbPool, table, ids)
	if err != nil {
		return err
	}
	if len(existing) == 0 {
		return nil
	}

	inValues := make([]interface{}, len(existing))
	for i, id := range existing {
		inValues[i] = id
	}
	base := dom.Domain{[]interface{}{"id", "in", inValues}}
	restricted, err := service.ApplyRecordRules(ctx, model, base, userID)
	if err != nil {
		return fmt.Errorf("failed to apply record rules: %w", err)
	}

	// A rule may filter on a function-search field (mail.thread's
	// message_partner_ids) or a dotted path into one; resolve those leaves into
	// an id membership test before the parser compiles this WHERE clause, the
	// same rewrite Search/Count/Exists apply to the caller's domain (APP-PROJ-001b).
	resolved, err := resolveRuleDomainFields(ctx, dbPool, model, restricted)
	if err != nil {
		return err
	}
	restricted = resolved

	visible, err := recordRuleVisibleIDs(ctx, dbPool, model, table, restricted)
	if err != nil {
		return err
	}
	allowed := make(map[int64]bool, len(visible))
	for _, id := range visible {
		allowed[id] = true
	}
	var blocked []int64
	for _, id := range existing {
		if !allowed[id] {
			blocked = append(blocked, id)
		}
	}
	if len(blocked) > 0 {
		return accessDenied("you are not allowed to access %s records %v", model, blocked)
	}
	return nil
}

// recordRuleVisibleIDs runs one id-only SELECT restricted to the record-rule
// domain. Unlike Search it deliberately applies neither the active-test filter
// nor the company scope: record rules and the company scope are separate
// concerns, and folding company filtering in here would turn the reference's
// dropped-row read into an AccessError and change existing behaviour.
func recordRuleVisibleIDs(ctx context.Context, dbPool *db.Pool, model, table string, domain dom.Domain) ([]int64, error) {
	builder := query.NewBuilder(table)
	if len(domain) > 0 {
		where, args, err := dom.ParseWithContextAndFields(ctx, domain, table, fieldTypeResolver(model))
		if err != nil {
			return nil, fmt.Errorf("failed to parse record rule domain: %w", err)
		}
		if where != "" {
			builder.Where(where, args...)
		}
	}
	statement, args := builder.Select("id").BuildSelect()
	rows, err := dbPool.Query(ctx, statement, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to evaluate record rules: %w", err)
	}
	defer rows.Close()
	var visible []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		visible = append(visible, id)
	}
	return visible, rows.Err()
}
