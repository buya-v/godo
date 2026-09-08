package operations

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
)

// validateRelationTargetCompanyAccess enforces the multi-company invariant for
// relation operations that link an existing record (many2many add/replace and
// one2many link). A non-superuser may only link a company-aware target record
// whose company is in their explicit membership set. Shared target models
// (without a company_id field) are exempt, mirroring the create/write guard.
func validateRelationTargetCompanyAccess(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, relationModel string, targetID int64) error {
	if reg == nil || security.IsSuperuser(ctx) {
		return nil
	}
	target, ok := reg.Get(relationModel)
	if !ok || target.Fields()["company_id"] == nil {
		return nil
	}
	securityService, hasSecurity := security.FromContext(ctx)
	if !hasSecurity {
		return nil
	}
	userID, _ := security.GetUserID(ctx)
	table := strings.ReplaceAll(relationModel, ".", "_")
	var companyID int64
	if err := dbPool.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(company_id, 0) FROM "%s" WHERE id = $1`, table), targetID).Scan(&companyID); err != nil {
		return fmt.Errorf("failed to validate company for %s: %w", relationModel, err)
	}
	if companyID <= 0 {
		return nil
	}
	allowed, err := securityService.CanAccessCompany(ctx, userID, companyID)
	if err != nil {
		return fmt.Errorf("failed to check company access: %w", err)
	}
	if !allowed {
		return fmt.Errorf("access denied: company %d is not allowed for user", companyID)
	}
	return nil
}

// getRecordCompanyID returns the company_id of a record, or 0 when company_id is
// NULL (a shared/neutral record) or the model has no company_id column.
func getRecordCompanyID(ctx context.Context, dbPool *db.Pool, model string, recordID int64) (int64, error) {
	table := strings.ReplaceAll(model, ".", "_")
	var companyID int64
	if err := dbPool.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(company_id, 0) FROM "%s" WHERE id = $1`, table), recordID).Scan(&companyID); err != nil {
		return 0, fmt.Errorf("failed to load company for %s id=%d: %w", model, recordID, err)
	}
	return companyID, nil
}

// validateRelationCompanyMatch enforces the Odoo invariant that a company-aware
// relation target belongs to the same company as the source record it is being
// linked to. Shared/neutral targets (company_id NULL/0) and models without a
// company_id field are exempt, and superusers bypass the check. This closes the
// gap where a user with access to multiple companies could link a record from
// one company onto a parent from another.
func validateRelationCompanyMatch(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, parentModel string, parentID int64, relationModel string, targetID int64) error {
	if reg == nil || security.IsSuperuser(ctx) {
		return nil
	}
	parent, ok := reg.Get(parentModel)
	if !ok || parent.Fields()["company_id"] == nil {
		return nil
	}
	target, ok := reg.Get(relationModel)
	if !ok || target.Fields()["company_id"] == nil {
		return nil
	}
	parentCompany, err := getRecordCompanyID(ctx, dbPool, parentModel, parentID)
	if err != nil {
		return err
	}
	targetCompany, err := getRecordCompanyID(ctx, dbPool, relationModel, targetID)
	if err != nil {
		return err
	}
	if parentCompany <= 0 || targetCompany <= 0 {
		return nil
	}
	if parentCompany != targetCompany {
		return fmt.Errorf("company mismatch: %s id=%d belongs to company %d, expected %d", relationModel, targetID, targetCompany, parentCompany)
	}
	return nil
}
