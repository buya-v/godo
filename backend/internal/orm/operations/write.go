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
	"github.com/rs/zerolog/log"
)

// Write updates records
func Write(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, constraintValidator *constraint.Validator, model string, table string, ids []int64, values map[string]interface{}) error {
	if len(ids) == 0 {
		return nil
	}

	// Check write permission
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		hasAccess, err := securityService.CheckAccess(ctx, model, security.PermWrite, userID)
		if err != nil {
			return fmt.Errorf("failed to check access: %w", err)
		}
		if !hasAccess {
			return fmt.Errorf("access denied: no write permission on model %s", model)
		}
	}

	// Validate constraints before writing
	// Exclude current record IDs from unique constraint checks
	if constraintValidator != nil {
		// For updates, exclude all IDs being updated from unique constraint checks
		// We'll check each ID separately to provide better error messages
		for _, id := range ids {
			if err := constraintValidator.ValidateWithExclude(ctx, model, values, &id); err != nil {
				return fmt.Errorf("constraint validation failed: %w", err)
			}
		}
	}

	// Add updated_at timestamp
	values["updated_at"] = time.Now()

	// Build UPDATE query
	builder := query.NewBuilder(table)

	// Add WHERE clause for IDs
	// Note: Placeholders will be renumbered in BuildUpdate to continue from SET clause
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = fmt.Sprintf("$%d", i+1) // Will be renumbered in BuildUpdate
		args[i] = id
	}
	builder.Where(fmt.Sprintf("id IN (%s)", strings.Join(placeholders, ", ")), args...)

	// Build query
	sql, queryArgs := builder.BuildUpdate(values)

	// Count placeholders in SQL to verify match
	placeholderCount := strings.Count(sql, "$")
	
	// Always log on error to help debug
	if placeholderCount != len(queryArgs) {
		log.Error().
			Str("sql", sql).
			Int("args_count", len(queryArgs)).
			Int("placeholder_count", placeholderCount).
			Interface("args", queryArgs).
			Msg("Write: Placeholder/argument count mismatch - DETAILED DEBUG")
		return fmt.Errorf("mismatched param and argument count: SQL has %d placeholders but %d arguments provided. SQL: %s, Args: %v", placeholderCount, len(queryArgs), sql, queryArgs)
	}
	
	// Debug logging (only if level is debug)
	log.Debug().
		Str("sql", sql).
		Int("args_count", len(queryArgs)).
		Int("placeholder_count", placeholderCount).
		Interface("args", queryArgs).
		Msg("Write: Executing UPDATE query")

	// Execute query
	_, err := dbPool.Exec(ctx, sql, queryArgs...)
	if err != nil {
		log.Error().
			Err(err).
			Str("sql", sql).
			Int("args_count", len(queryArgs)).
			Int("placeholder_count", placeholderCount).
			Msg("Write: Failed to execute UPDATE")
		return fmt.Errorf("failed to update records: %w", err)
	}

	// Trigger recomputation for computed fields that depend on changed fields
	if reg != nil && recomputeMgr != nil {
		if _, err := reg.Get(model); err == nil {
			// Mark dependents for recomputation for each changed field
			for changedField := range values {
				// Skip system fields
				if changedField == "updated_at" || changedField == "created_at" {
					continue
				}
				recomputeMgr.MarkDependents(model, changedField, ids)
			}

			// Process pending recomputations (for stored computed fields)
			if err := recomputeMgr.ProcessPending(ctx, model, table, 10); err != nil {
				log.Warn().Err(err).Msg("Failed to process pending recomputations")
				// Don't fail the write operation if recomputation fails
			}
		}
	}

	return nil
}

// WriteOne updates a single record
func WriteOne(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, constraintValidator *constraint.Validator, model string, table string, id int64, values map[string]interface{}) error {
	return Write(ctx, dbPool, reg, recomputeMgr, constraintValidator, model, table, []int64{id}, values)
}

// ValidateWrite validates values before update
func ValidateWrite(ctx context.Context, reg *registry.Registry, model string, values map[string]interface{}) error {
	if reg == nil {
		return nil // Skip validation if no registry
	}

	modelDef, err := reg.Get(model)
	if err != nil {
		return fmt.Errorf("model %s not found: %w", model, err)
	}

	// Check readonly fields
	for fieldName, field := range modelDef.Fields {
		if field.Readonly {
			if _, exists := values[fieldName]; exists {
				return fmt.Errorf("field '%s' is readonly and cannot be updated", fieldName)
			}
		}
	}

	// Use existing validation from rest package for type checking
	// Note: Full validation happens in rest.ValidateRecord
	return nil
}

