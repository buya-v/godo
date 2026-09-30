package operations

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
)

// validateTargetRecordsCompanyMembership enforces the multi-company invariant
// for mutations (write/update and unlink) that address existing records by id.
// Read paths scope results through the environment company, but a caller who
// already knows an out-of-scope id could otherwise update or delete a record
// belonging to a company outside their membership set whenever the mutation
// does not itself touch company_id. A non-superuser may only mutate a
// company-scoped target record whose company is in their explicit membership
// set. Shared records (company_id NULL/0) and models without a registered
// company_id field are exempt, mirroring the create and relation guards.
func validateTargetRecordsCompanyMembership(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, ids []int64) error {
	if len(ids) == 0 || dbPool == nil || reg == nil || security.IsSuperuser(ctx) {
		return nil
	}
	securityService, hasSecurity := security.FromContext(ctx)
	if !hasSecurity {
		return nil
	}
	modelDef, ok := reg.Get(model)
	if !ok || modelDef.Fields()["company_id"] == nil {
		return nil
	}
	userID, _ := security.GetUserID(ctx)
	table := strings.ReplaceAll(model, ".", "_")

	// Load the distinct companies of the target records in a single round trip;
	// NULL/0 (shared/neutral) records are dropped here and need no check.
	rows, err := dbPool.Query(ctx, fmt.Sprintf(`SELECT DISTINCT COALESCE(company_id, 0) FROM "%s" WHERE id = ANY($1)`, table), ids)
	if err != nil {
		return fmt.Errorf("failed to load target record companies for %s: %w", model, err)
	}
	defer rows.Close()
	companies := make([]int64, 0, len(ids))
	for rows.Next() {
		var companyID int64
		if err := rows.Scan(&companyID); err != nil {
			return fmt.Errorf("failed to scan target record company for %s: %w", model, err)
		}
		if companyID > 0 {
			companies = append(companies, companyID)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to iterate target record companies for %s: %w", model, err)
	}

	for _, companyID := range companies {
		allowed, err := securityService.CanAccessOrganisation(ctx, userID, companyID)
		if err != nil {
			return fmt.Errorf("failed to check company access: %w", err)
		}
		if !allowed {
			return accessDenied("company %d is not allowed for user", companyID)
		}
	}
	return nil
}

// ApplyAllowedCompanyScope validates an explicit read scope against the
// caller's allowed companies and, on success, returns a context whose
// environment carries it (the equivalent of Odoo's
// context.allowed_company_ids). Reads then answer for every company in the
// list instead of only the environment's single current company.
//
// A non-superuser naming a company outside their memberships is refused with
// the reference's AccessError wording. An empty list leaves the context
// unchanged so the single-company fallback still applies; malformed entries are
// ignored, as the caller's context is free-form.
func ApplyAllowedOrganisationScope(ctx context.Context, companyIDs []int64) (context.Context, error) {
	if len(companyIDs) == 0 {
		return ctx, nil
	}
	envObj, ok := env.FromContext(ctx)
	if !ok || envObj == nil {
		return ctx, nil
	}
	if !envObj.IsSuperuser() {
		for _, id := range companyIDs {
			if !envObj.HasOrganisation(id) {
				return ctx, accessDenied("Access to unauthorized or invalid companies.")
			}
		}
	}
	return env.WithEnv(ctx, envObj.WithOrganisationScope(companyIDs)), nil
}
