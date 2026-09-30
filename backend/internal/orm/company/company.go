package company

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
)

// GetUserCompany gets the user's default company ID
func GetUserOrganisation(ctx context.Context, dbPool *db.Pool, userID int64) (int64, error) {
	var companyID sql.NullInt64
	err := dbPool.QueryRow(ctx, `
		SELECT company_id
		FROM res_users
		WHERE id = $1
	`, userID).Scan(&companyID)

	if err != nil {
		return 0, fmt.Errorf("failed to get user company: %w", err)
	}

	if !companyID.Valid {
		// User has no company, return 0 (no company filtering)
		return 0, nil
	}

	return companyID.Int64, nil
}

// AddCompanyDomain adds company filtering for a single company to a domain.
// If companyID is 0, no filtering is applied.
func AddOrganisationDomain(domain dom.Domain, companyID int64, companyField string) dom.Domain {
	if companyID == 0 {
		return domain
	}
	return AddOrganisationScopeDomain(domain, []int64{companyID}, companyField)
}

// CompanyScopeAdmitsShared reports whether a model's multi-company scope admits
// records that carry no company. The reference expresses the scope as one
// global ir.rule per model, and the domains are not uniform: crm.lead
// ('CRM Lead Multi-Company'), project.project ('Project: multi-company') and
// project.task ('Project/Task: multi-company') all read
// ('company_id', 'in', company_ids + [False]), and res.partner carries the same
// shape, but sale.order ('Sales Order multi-company') reads
// ('company_id', 'in', company_ids) with no False, so a company-less order is
// hidden. The reference also refuses to create one -- sale.order.company_id is
// required there -- so the stricter rule is consistent with the data.
//
// Every other company-aware model keeps the shared-admitting default, which is
// the behaviour godo already had; only models whose reference rule omits False
// need an entry here.
func OrganisationScopeAdmitsShared(model string) bool {
	switch model {
	case "sale.order":
		return false
	default:
		return true
	}
}

// AddCompanyScopeDomain adds company filtering for a set of companies to a
// domain. If companyIDs is empty, no filtering is applied.
//
// A record with no company is shared by every company. The reference's
// multi-company record rules say so explicitly -- res.partner's is
// ['|', ('company_id', '=', False), ('company_id', 'in', company_ids)] -- and a
// restricted user of the pinned reference sees such a contact next to their own
// company's. Filtering on a single company_id alone hid them. One company keeps
// the (field = X) leaf; several use (field in IDs), which is what the
// reference's rule does with the list of allowed companies.
func AddOrganisationScopeDomain(domain dom.Domain, companyIDs []int64, companyField string) dom.Domain {
	return addCompanyScopeDomain(domain, companyIDs, companyField, true)
}

// AddCompanyScopeDomainForModel applies a model's multi-company scope using the
// model's rule shape (CompanyScopeAdmitsShared). Read/search paths that know the
// model use this; AddCompanyScopeDomain keeps the shared-admitting default for
// callers that scope a bare company field without a model.
func AddOrganisationScopeDomainForModel(domain dom.Domain, companyIDs []int64, model string) dom.Domain {
	return addCompanyScopeDomain(domain, companyIDs, "company_id", OrganisationScopeAdmitsShared(model))
}

func addCompanyScopeDomain(domain dom.Domain, companyIDs []int64, companyField string, admitsShared bool) dom.Domain {
	if len(companyIDs) == 0 {
		return domain
	}

	if companyField == "" {
		companyField = "company_id"
	}

	var companyLeaf []interface{}
	if len(companyIDs) == 1 {
		companyLeaf = []interface{}{companyField, "=", companyIDs[0]}
	} else {
		ids := make([]interface{}, len(companyIDs))
		for i, id := range companyIDs {
			ids[i] = id
		}
		companyLeaf = []interface{}{companyField, "in", ids}
	}

	var companyFilter []interface{}
	if admitsShared {
		companyFilter = []interface{}{"|",
			[]interface{}{companyField, "=", false},
			companyLeaf,
		}
	} else {
		companyFilter = companyLeaf
	}

	// If domain is empty, return just the company filter
	if len(domain) == 0 {
		return dom.Domain{companyFilter}
	}

	// Combine with AND as an explicit prefix group. Every operand must have
	// the dynamic type []interface{}: the domain parser inspects operands with
	// .([]interface{}) type assertions, which fail for the named dom.Domain
	// type. Passing the caller domain through as a dom.Domain made the parser
	// skip it silently, dropping both the caller's own filters and any record
	// rules already folded into the domain by security.ApplyRecordRules.
	return dom.Domain{[]interface{}{"&", companyFilter, dom.Operand(domain)}}
}

// IsCompanyAware checks if a model has company_id field
func IsOrganisationAware(modelFields map[string]interface{}) bool {
	// Check if model has company_id field
	// This is a simplified check - in production, check the registry
	_, hasCompanyID := modelFields["company_id"]
	return hasCompanyID
}
