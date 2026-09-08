package company

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
)

// GetUserCompany gets the user's default company ID
func GetUserCompany(ctx context.Context, dbPool *db.Pool, userID int64) (int64, error) {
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

// AddCompanyDomain adds company filtering to a domain
// If companyID is 0, no filtering is applied
func AddCompanyDomain(domain dom.Domain, companyID int64, companyField string) dom.Domain {
	if companyID == 0 {
		return domain
	}

	if companyField == "" {
		companyField = "company_id"
	}

	// Add company filter: [('company_id', '=', companyID)]
	companyFilter := []interface{}{companyField, "=", companyID}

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
	return dom.Domain{[]interface{}{"&", companyFilter, callerOperand(domain)}}
}

// callerOperand converts a caller domain into a single parser-compatible
// operand, preserving its logical structure.
//
// A domain reaches this function in one of three shapes:
//   - prefix form, e.g. ["&", opA, opB] or ["|", leafA, leafB], which is
//     already a complete expression and is passed through as a nested group;
//   - a single leaf or group wrapped in a one-element list, which is unwrapped;
//   - several leaves implicitly ANDed, which become an explicit "&" group.
//
// The returned value is always a plain []interface{} so the parser's operand
// type assertions succeed.
func callerOperand(domain dom.Domain) []interface{} {
	if op, ok := domain[0].(string); ok && (op == "&" || op == "|" || op == "!") {
		// Already a complete prefix expression.
		return []interface{}(domain)
	}

	if len(domain) == 1 {
		switch v := domain[0].(type) {
		case dom.Domain:
			return []interface{}(v)
		case []interface{}:
			return v
		}
	}

	operand := make([]interface{}, 0, len(domain)+1)
	operand = append(operand, "&")
	for _, item := range domain {
		if nested, ok := item.(dom.Domain); ok {
			operand = append(operand, []interface{}(nested))
			continue
		}
		operand = append(operand, item)
	}
	return operand
}

// IsCompanyAware checks if a model has company_id field
func IsCompanyAware(modelFields map[string]interface{}) bool {
	// Check if model has company_id field
	// This is a simplified check - in production, check the registry
	_, hasCompanyID := modelFields["company_id"]
	return hasCompanyID
}
