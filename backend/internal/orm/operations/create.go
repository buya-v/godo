package operations

import (
	"context"
	"fmt"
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

// CreateBatch creates multiple records
func CreateBatch(ctx context.Context, dbPool *db.Pool, model string, table string, records []map[string]interface{}) ([]int64, error) {
	if len(records) == 0 {
		return []int64{}, nil
	}

	ids := make([]int64, 0, len(records))
	
	// Add timestamps to all records
	now := time.Now()
	for _, record := range records {
		record["created_at"] = now
		record["updated_at"] = now
	}

	// For now, create records one by one
	// TODO: Optimize with batch insert when all records have same fields
	for _, record := range records {
		id, err := Create(ctx, dbPool, nil, nil, nil, model, table, record) // TODO: Pass registry, recomputeMgr, constraint validator
		if err != nil {
			return nil, fmt.Errorf("failed to create record: %w", err)
		}
		ids = append(ids, id)
	}

	return ids, nil
}

// ValidateCreate validates values before creation
func ValidateCreate(ctx context.Context, model string, values map[string]interface{}) error {
	// TODO: Implement validation
	// - Check required fields
	// - Validate field types
	// - Check constraints
	return nil
}

