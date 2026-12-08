package operations

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/company"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/jackc/pgx/v5"
)

// Parent-document scope (modules-actions-services G2).
//
// mail.message, mail.followers, mail.activity and ir.attachment rows belong to
// a document named by a (model, res_id) pair. For a non-superuser such a row is
// visible only when its parent document is readable by the caller through the
// ORM -- the parent model's read ACL, its record rules and the Organisation
// scope -- and writable (write, unlink, create) only when the parent is
// visible and the caller holds the write ACL on the parent model.
//
// The scope is compiled into SQL and ANDed onto the WHERE clause of Search,
// Count, Exists and ReadGroup, so LIMIT/OFFSET, counts and group totals are
// computed over the visible rows only. Per call it costs one SELECT DISTINCT
// of the parent models present among the matching rows, then one
// `res_id IN (SELECT id FROM <parent> WHERE <rules + Organisation scope>)`
// subquery per parent model inside the same statement. Read, Write, Unlink,
// Create and generate_access_token check ids through RequireParentAccess, which
// evaluates the same predicate on `id = ANY(ids)`.
//
// Rows with no parent (res_id unset):
//   - mail.message: godo has no Discuss channel model, so a parentless message
//     is private to its creator, its author partner and (read only) the
//     partners it notified through mail.notification.
//   - mail.activity: its creator and its assignee (user_id).
//   - ir.attachment: its creator (create_uid), matching the REST attachment
//     endpoints; a public attachment is readable, as it is there.
//   - mail.followers: nobody but the superuser.
// A row naming a res_id without a model, or a model the registry does not
// know, matches no branch and is hidden (fail closed).

// parentScopeSpec describes how a scoped model names its parent document.
type parentScopeSpec struct {
	modelColumn string
}

var parentScopedModels = map[string]parentScopeSpec{
	"mail.message":   {modelColumn: "model"},
	"mail.followers": {modelColumn: "res_model"},
	"mail.activity":  {modelColumn: "res_model"},
	"ir.attachment":  {modelColumn: "res_model"},
}

// parentScopeColumns are the columns whose change moves a row to another
// parent; a write touching one is re-checked after the UPDATE.
var parentScopeColumns = map[string]bool{"model": true, "res_model": true, "res_id": true}

// ParentAccess is the access a caller needs on a row's parent document.
type ParentAccess int

const (
	// ParentRead: the parent must be readable.
	ParentRead ParentAccess = iota
	// ParentWrite: the parent must be readable and its model writable.
	ParentWrite
)

// isParentScoped reports whether model's rows are scoped by their parent.
func isParentScoped(model string) bool {
	_, ok := parentScopedModels[model]
	return ok
}

// parentScopeReplacesCompanyScope reports that the Organisation scope must not
// be applied to model's own rows: a parent-scoped model with no company_id
// field (the mail tables have no such column) is scoped through its parent,
// whose subquery carries the Organisation scope. Adding company_id to their
// WHERE clause made every scoped search fail with SQLSTATE 42703.
func parentScopeReplacesCompanyScope(model string) bool {
	if !isParentScoped(model) {
		return false
	}
	modelDef, ok := registry.GetRegistry().Get(model)
	if !ok {
		// Unknown fields: keep the Organisation scope (fail closed).
		return false
	}
	_, hasCompany := modelDef.Fields()["company_id"]
	return !hasCompany
}

var placeholderPattern = regexp.MustCompile(`\$(\d+)`)

// shiftPlaceholders renumbers $n placeholders by offset.
func shiftPlaceholders(sql string, offset int) string {
	if offset == 0 {
		return sql
	}
	return placeholderPattern.ReplaceAllStringFunc(sql, func(match string) string {
		n, err := strconv.Atoi(match[1:])
		if err != nil {
			return match
		}
		return "$" + strconv.Itoa(n+offset)
	})
}

// parentScopeClause returns the SQL predicate restricting table's rows to those
// whose parent the caller may access in mode. Its placeholders start at
// $(argOffset+1). filterWhere/filterArgs (placeholders from $1) narrow the
// SELECT DISTINCT of parent models to the rows the caller is asking about.
// applies is false when no restriction applies: an unscoped model, no
// security service, or a superuser.
func parentScopeClause(ctx context.Context, dbPool *db.Pool, model, table string, mode ParentAccess, filterWhere string, filterArgs []interface{}, argOffset int) (clause string, args []interface{}, applies bool, err error) {
	spec, scoped := parentScopedModels[model]
	if !scoped {
		return "", nil, false, nil
	}
	service, hasSecurity := security.FromContext(ctx)
	if !hasSecurity || service == nil || security.IsSuperuser(ctx) {
		return "", nil, false, nil
	}
	userID, _ := security.GetUserID(ctx)
	if userID <= 0 {
		return "FALSE", nil, true, nil
	}

	col := fmt.Sprintf(`%s."%s"`, table, spec.modelColumn)
	resID := fmt.Sprintf(`%s."res_id"`, table)
	hasParent := fmt.Sprintf(`(%s IS NOT NULL AND %s <> '' AND %s IS NOT NULL AND %s <> 0)`, col, col, resID, resID)
	next := func(value interface{}) string {
		args = append(args, value)
		return "$" + strconv.Itoa(argOffset+len(args))
	}

	parentModels, err := distinctParentModels(ctx, dbPool, table, col, hasParent, filterWhere, filterArgs)
	if err != nil {
		return "", nil, false, err
	}
	reg := registry.GetRegistry()
	permission := security.PermRead
	if mode == ParentWrite {
		permission = security.PermWrite
	}

	var branches []string
	for _, parent := range parentModels {
		parentDef, known := reg.Get(parent)
		if !known {
			continue
		}
		allowed, accessErr := service.CheckAccess(ctx, parent, permission, userID)
		if accessErr != nil {
			return "", nil, false, fmt.Errorf("failed to check access on parent model %s: %w", parent, accessErr)
		}
		if !allowed {
			continue
		}
		modelArg := next(parent)
		subquery, subArgs, subErr := visibleParentSubquery(ctx, dbPool, service, userID, parent, parentDef, argOffset+len(args))
		if subErr != nil {
			return "", nil, false, subErr
		}
		args = append(args, subArgs...)
		branches = append(branches, fmt.Sprintf(`(%s = %s AND %s IN (%s))`, col, modelArg, resID, subquery))
	}

	parentless := fmt.Sprintf(`(%s IS NULL OR %s = 0)`, resID, resID)
	switch model {
	case "mail.message":
		partnerID, partnerErr := userPartnerID(ctx, dbPool, userID)
		if partnerErr != nil {
			return "", nil, false, partnerErr
		}
		uidArg, partnerArg := next(userID), next(partnerID)
		owner := fmt.Sprintf(`%s.create_uid = %s OR %s.author_id = %s`, table, uidArg, table, partnerArg)
		if mode == ParentRead {
			owner += fmt.Sprintf(` OR EXISTS (SELECT 1 FROM mail_notification n WHERE n.mail_message_id = %s.id AND n.res_partner_id = %s)`, table, partnerArg)
		}
		// A message with a model but no record, or no model at all, has no
		// document to defer to.
		parentless = fmt.Sprintf(`(NOT %s)`, hasParent)
		branches = append(branches, fmt.Sprintf(`(%s AND (%s))`, parentless, owner))
	case "mail.activity":
		uidArg := next(userID)
		branches = append(branches, fmt.Sprintf(`(%s AND (%s.create_uid = %s OR %s.user_id = %s))`, parentless, table, uidArg, table, uidArg))
	case "ir.attachment":
		uidArg := next(userID)
		branches = append(branches, fmt.Sprintf(`(%s AND %s.create_uid = %s)`, parentless, table, uidArg))
		if mode == ParentRead {
			branches = append(branches, fmt.Sprintf(`%s.public IS TRUE`, table))
		}
	}

	if len(branches) == 0 {
		return "FALSE", args, true, nil
	}
	return "(" + strings.Join(branches, " OR ") + ")", args, true, nil
}

// distinctParentModels lists the parent models named by table's rows that
// match filterWhere (all rows when it is empty), sorted.
func distinctParentModels(ctx context.Context, dbPool *db.Pool, table, col, hasParent, filterWhere string, filterArgs []interface{}) ([]string, error) {
	sql := fmt.Sprintf(`SELECT DISTINCT %s FROM %s WHERE %s`, col, table, hasParent)
	if filterWhere != "" {
		sql += " AND (" + filterWhere + ")"
	}
	rows, err := dbPool.Query(ctx, sql, filterArgs...)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve parent models: %w", err)
	}
	defer rows.Close()
	var models []string
	for rows.Next() {
		var model string
		if err := rows.Scan(&model); err != nil {
			return nil, err
		}
		models = append(models, model)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Strings(models)
	return models, nil
}

// visibleParentSubquery builds `SELECT id FROM <parent table> WHERE ...` over
// the parent records the caller may read: its record rules (with
// function-search leaves resolved) and the Organisation scope, exactly as
// Search applies them, but with archived parents included (their messages and
// attachments stay visible, as the REST attachment endpoints decide).
// Placeholders start at $(offset+1).
func visibleParentSubquery(ctx context.Context, dbPool *db.Pool, service *security.Service, userID int64, parent string, parentDef *registry.Model, offset int) (string, []interface{}, error) {
	domain, err := service.ApplyRecordRules(ctx, parent, dom.Domain{}, userID)
	if err != nil {
		return "", nil, fmt.Errorf("failed to apply record rules of parent model %s: %w", parent, err)
	}
	domain, err = resolveRuleDomainFields(ctx, dbPool, parent, domain)
	if err != nil {
		return "", nil, err
	}
	if _, hasCompany := parentDef.Fields()["company_id"]; hasCompany && !isGlobalModel(parent) {
		if envObj, hasEnv := env.FromContext(ctx); hasEnv {
			domain = company.AddOrganisationScopeDomainForModel(domain, envObj.ReadScope(), parent)
		}
	}
	table := parentDef.Table()
	sql := fmt.Sprintf(`SELECT id FROM %s`, table)
	if len(domain) == 0 {
		return sql, nil, nil
	}
	where, args, err := dom.ParseWithContextAndFields(ctx, domain, table, fieldTypeResolver(parent))
	if err != nil {
		return "", nil, fmt.Errorf("failed to parse record rules of parent model %s: %w", parent, err)
	}
	if where == "" {
		return sql, nil, nil
	}
	return sql + " WHERE " + shiftPlaceholders(where, offset), args, nil
}

// userPartnerID returns the caller's res.partner id, 0 when there is none.
func userPartnerID(ctx context.Context, dbPool *db.Pool, userID int64) (int64, error) {
	var partnerID *int64
	err := dbPool.QueryRow(ctx, `SELECT partner_id FROM res_users WHERE id = $1`, userID).Scan(&partnerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("failed to resolve the caller's partner: %w", err)
	}
	if partnerID == nil {
		return 0, nil
	}
	return *partnerID, nil
}

// addParentScope ANDs the parent scope onto a query whose WHERE so far is
// where/whereArgs. It returns the extra condition and its args (placeholders
// following whereArgs), or "" when no scope applies.
func addParentScope(ctx context.Context, dbPool *db.Pool, model, table, where string, whereArgs []interface{}) (string, []interface{}, error) {
	clause, args, applies, err := parentScopeClause(ctx, dbPool, model, table, ParentRead, where, whereArgs, len(whereArgs))
	if err != nil || !applies {
		return "", nil, err
	}
	return clause, args, nil
}

// RequireParentAccess refuses, with the reference's AccessError, any existing
// id among ids whose parent document the caller may not access in mode. It
// is a no-op for unscoped models, superusers and contexts without a security
// service. Ids that do not exist are left to the caller's own handling.
func RequireParentAccess(ctx context.Context, dbPool *db.Pool, model, table string, ids []int64, mode ParentAccess) error {
	if len(ids) == 0 || !isParentScoped(model) {
		return nil
	}
	filter := fmt.Sprintf(`%s.id = ANY($1)`, table)
	filterArgs := []interface{}{ids}
	clause, args, applies, err := parentScopeClause(ctx, dbPool, model, table, mode, filter, filterArgs, len(filterArgs))
	if err != nil {
		return err
	}
	if !applies {
		return nil
	}
	rows, err := dbPool.Query(ctx, fmt.Sprintf(`SELECT id FROM %s WHERE %s AND %s`, table, filter, clause), append(filterArgs, args...)...)
	if err != nil {
		return fmt.Errorf("failed to evaluate parent access: %w", err)
	}
	allowed := make(map[int64]bool, len(ids))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		allowed[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var withheld []int64
	for _, id := range ids {
		if !allowed[id] {
			withheld = append(withheld, id)
		}
	}
	if len(withheld) == 0 {
		return nil
	}
	existing, err := ExistingIDs(ctx, dbPool, table, withheld)
	if err != nil {
		return err
	}
	if len(existing) == 0 {
		return nil
	}
	verb := "read"
	if mode == ParentWrite {
		verb = "modify"
	}
	return accessDenied("you are not allowed to %s %s records %v: their document is not accessible", verb, model, existing)
}

// valuesMoveParent reports whether a write changes the parent of the rows.
func valuesMoveParent(values map[string]interface{}) bool {
	for column := range values {
		if parentScopeColumns[column] {
			return true
		}
	}
	return false
}
