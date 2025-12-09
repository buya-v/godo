package operations

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/db/query"
	"github.com/odoo-core/platform/internal/orm/computed"
	"github.com/odoo-core/platform/internal/orm/constraint"
	"github.com/odoo-core/platform/internal/orm/registry"
	"github.com/odoo-core/platform/internal/security"
)

// Create creates a new record
func Create(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, constraintValidator *constraint.Validator, model string, table string, values map[string]interface{}) (int64, error) {
	// Check create permission
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		hasAccess, err := securityService.CheckAccess(ctx, model, security.PermCreate, userID)
		if err != nil {
			return 0, fmt.Errorf("failed to check access: %w", err)
		}
		if !hasAccess {
			return 0, fmt.Errorf("access denied: no create permission on model %s", model)
		}
	}

	// Validate constraints before creating
	if constraintValidator != nil {
		if err := constraintValidator.Validate(ctx, model, values); err != nil {
			return 0, fmt.Errorf("constraint validation failed: %w", err)
		}
	}

	// Add timestamps
	now := time.Now()
	values["created_at"] = now
	values["updated_at"] = now

	// Build INSERT query
	builder := query.NewBuilder(table)
	sql, args := builder.BuildInsert(values)

	// Execute query and get the new ID
	var id int64
	err := dbPool.QueryRow(ctx, sql+" RETURNING id", args...).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("failed to create record: %w", err)
	}

	// Compute stored computed fields after creation
	if reg != nil && recomputeMgr != nil {
		if modelDef, err := reg.Get(model); err == nil {
			// Get all stored computed fields
			for fieldName, field := range modelDef.Fields {
				if field.Compute != "" && field.Store {
					// Mark for recomputation
					recomputeMgr.MarkForRecompute(model, fieldName, []int64{id})
				}
			}
			// Process pending recomputations
			if err := recomputeMgr.ProcessPending(ctx, model, table, 10); err != nil {
				// Log but don't fail creation
				// TODO: Add proper logging
				_ = err
			}
		}
	}

	return id, nil
}

// CreateBatch creates multiple records using optimized batch INSERT
func CreateBatch(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, constraintValidator *constraint.Validator, model string, table string, records []map[string]interface{}) ([]int64, error) {
	if len(records) == 0 {
		return []int64{}, nil
	}

	// Add timestamps to all records
	now := time.Now()
	for _, record := range records {
		record["created_at"] = now
		record["updated_at"] = now
	}

	// Check if all records have the same fields (optimized path)
	if allSameFields(records) {
		return createBatchOptimized(ctx, dbPool, table, records)
	}

	// Fallback: create records one by one if fields differ
	ids := make([]int64, 0, len(records))
	for _, record := range records {
		id, err := Create(ctx, dbPool, reg, recomputeMgr, constraintValidator, model, table, record)
		if err != nil {
			return nil, fmt.Errorf("failed to create record: %w", err)
		}
		ids = append(ids, id)
	}

	return ids, nil
}

// allSameFields checks if all records have the same set of fields
func allSameFields(records []map[string]interface{}) bool {
	if len(records) <= 1 {
		return true
	}

	// Get field set from first record
	firstFields := make(map[string]bool)
	for field := range records[0] {
		firstFields[field] = true
	}

	// Check if all other records have the same fields
	for i := 1; i < len(records); i++ {
		if len(records[i]) != len(firstFields) {
			return false
		}
		for field := range records[i] {
			if !firstFields[field] {
				return false
			}
		}
	}

	return true
}

// createBatchOptimized creates multiple records with same fields using single INSERT
func createBatchOptimized(ctx context.Context, dbPool *db.Pool, table string, records []map[string]interface{}) ([]int64, error) {
	if len(records) == 0 {
		return []int64{}, nil
	}

	// Get field names from first record (all records have same fields)
	firstRecord := records[0]
	fields := make([]string, 0, len(firstRecord))
	for field := range firstRecord {
		fields = append(fields, field)
	}

	// Sort fields for consistent ordering
	for i := 0; i < len(fields)-1; i++ {
		for j := i + 1; j < len(fields); j++ {
			if fields[i] > fields[j] {
				fields[i], fields[j] = fields[j], fields[i]
			}
		}
	}

	// Build batch INSERT query: INSERT INTO table (cols...) VALUES (vals1), (vals2), ...
	var valueRows []string
	var args []interface{}
	argIndex := 1

	for _, record := range records {
		var placeholders []string
		for _, field := range fields {
			placeholders = append(placeholders, fmt.Sprintf("$%d", argIndex))
			args = append(args, record[field])
			argIndex++
		}
		valueRows = append(valueRows, "("+strings.Join(placeholders, ", ")+")")
	}

	// Build SQL query
	sql := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES %s RETURNING id",
		table,
		strings.Join(fields, ", "),
		strings.Join(valueRows, ", "),
	)

	// Execute query and get all IDs
	rows, err := dbPool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to batch insert records: %w", err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan ID: %w", err)
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	return ids, nil
}

// ValidateCreate validates values before creation
func ValidateCreate(ctx context.Context, reg *registry.Registry, model string, values map[string]interface{}) error {
	if reg == nil {
		return nil // Skip validation if no registry
	}

	modelDef, err := reg.Get(model)
	if err != nil {
		return fmt.Errorf("model %s not found: %w", model, err)
	}

	// Check required fields
	for fieldName, field := range modelDef.Fields {
		// Skip computed fields (they're computed, not provided)
		if field.Compute != "" {
			continue
		}
		
		// Skip readonly fields (they shouldn't be in create request)
		if field.Readonly {
			continue
		}

		// Check if required field is missing
		if field.Required {
			value, exists := values[fieldName]
			if !exists || value == nil || value == "" {
				return fmt.Errorf("required field '%s' is missing", fieldName)
			}
		}
	}

	// Use existing validation from rest package for type checking
	// Note: This is a simple validation - full validation happens in rest.ValidateRecord
	return nil
}

