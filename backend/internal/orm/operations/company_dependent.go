package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
)

// companyDependentKey returns the JSONB map key for a company context. Odoo
// stores the neutral (cross-company) value under the string "false", which is
// how Python's False serializes into a JSON object key.
func companyDependentKey(companyID int64) string {
	if companyID <= 0 {
		return "false"
	}
	return strconv.FormatInt(companyID, 10)
}

// decodeCompanyDependentObject normalizes the raw database representation of a
// company-dependent JSONB value into a map keyed by company ID string. pgx may
// surface JSONB as []byte, string, or an already-decoded map depending on how
// the row was scanned, so all three forms are accepted.
func decodeCompanyDependentObject(raw interface{}) (map[string]interface{}, bool) {
	switch v := raw.(type) {
	case nil:
		return nil, false
	case map[string]interface{}:
		return v, true
	case []byte:
		var m map[string]interface{}
		if err := json.Unmarshal(v, &m); err != nil {
			return nil, false
		}
		return m, true
	case string:
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(v), &m); err != nil {
			return nil, false
		}
		return m, true
	default:
		return nil, false
	}
}

// resolveCompanyDependent resolves a raw company-dependent JSONB value to the
// scalar for the current company, falling back to the neutral value stored
// under "false". Unlike Odoo's Python truthiness fallback (`value.get(cid) or
// value.get(False)`), a present-but-nil company value is not re-resolved here.
func resolveCompanyDependent(raw interface{}, companyID int64) interface{} {
	m, ok := decodeCompanyDependentObject(raw)
	if !ok {
		return nil
	}
	key := companyDependentKey(companyID)
	if v, exists := m[key]; exists && v != nil {
		return v
	}
	if v, exists := m["false"]; exists && v != nil {
		return v
	}
	return nil
}

// resolveCompanyDependentReads rewrites the raw JSONB of every company-dependent
// field on the returned records into the scalar for the environment's company.
func resolveCompanyDependentReads(ctx context.Context, modelDef *registry.Model, results []map[string]interface{}) {
	if modelDef == nil || len(results) == 0 {
		return
	}
	companyID := int64(0)
	if envObj, ok := env.FromContext(ctx); ok {
		companyID = envObj.Organisation()
	}
	for _, record := range results {
		for fieldName, field := range modelDef.Fields() {
			if !field.OrganisationDependent() {
				continue
			}
			if raw, ok := record[fieldName]; ok {
				record[fieldName] = resolveCompanyDependent(raw, companyID)
			}
		}
	}
}

// encodeCompanyDependentPatch builds the JSONB object that stores value for the
// current company. The scalar value is validated to be JSON-serializable so a
// non-serializable write fails before reaching the database.
func encodeCompanyDependentPatch(companyID int64, value interface{}) (map[string]interface{}, error) {
	if _, err := json.Marshal(value); err != nil {
		return nil, fmt.Errorf("value is not JSON-serializable: %w", err)
	}
	return map[string]interface{}{companyDependentKey(companyID): value}, nil
}

// writeCompanyDependentFields merges each company-dependent scalar into the
// existing JSONB column with PostgreSQL's `jsonb || jsonb` operator, which
// overwrites the current company's key while preserving every other company's
// value. A NULL column is treated as an empty object.
func writeCompanyDependentFields(ctx context.Context, dbPool *db.Pool, table string, ids []int64, values map[string]interface{}) error {
	if len(ids) == 0 || len(values) == 0 {
		return nil
	}
	companyID := int64(0)
	if envObj, ok := env.FromContext(ctx); ok {
		companyID = envObj.Organisation()
	}

	placeholders := make([]string, len(ids))
	idArgs := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = fmt.Sprintf("$%d", i+2)
		idArgs[i] = id
	}
	inClause := strings.Join(placeholders, ", ")

	for fieldName, value := range values {
		patch, err := encodeCompanyDependentPatch(companyID, value)
		if err != nil {
			return fmt.Errorf("company-dependent field %s: %w", fieldName, err)
		}
		sql := fmt.Sprintf(
			`UPDATE "%s" SET "%s" = COALESCE("%s", '{}'::jsonb) || $1::jsonb WHERE id IN (%s)`,
			table, fieldName, fieldName, inClause,
		)
		args := append([]interface{}{patch}, idArgs...)
		if _, err := dbPool.Exec(ctx, sql, args...); err != nil {
			return fmt.Errorf("failed to write company-dependent field %s: %w", fieldName, err)
		}
	}
	return nil
}
