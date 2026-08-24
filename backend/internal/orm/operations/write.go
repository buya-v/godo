package operations

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/db/query"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/orm/translation"
	"github.com/buya-v/godo/internal/security"

	"github.com/rs/zerolog/log"
)

// Write updates records
func Write(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, constraintValidator *constraint.Validator, model string, table string, ids []int64, values map[string]interface{}) error {
	if len(ids) == 0 {
		return nil
	}

	// Check bulk operation limit
	if err := CheckBulkLimit(len(ids)); err != nil {
		return err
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

	// Check field-level write permissions
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		var restrictedFields []string
		for fieldName := range values {
			// Skip system fields
			if fieldName == "id" || fieldName == "created_at" || fieldName == "updated_at" {
				continue
			}

			hasFieldAccess, err := securityService.CheckFieldAccess(ctx, model, fieldName, security.PermWrite, userID)
			if err != nil {
				return fmt.Errorf("failed to check field access for %s: %w", fieldName, err)
			}
			if !hasFieldAccess {
				restrictedFields = append(restrictedFields, fieldName)
			}
		}
		// Return error if user tried to write to restricted fields
		if len(restrictedFields) > 0 {
			return fmt.Errorf("access denied: no write permission on field(s): %s", strings.Join(restrictedFields, ", "))
		}
	}

	// Get language from environment
	lang := "en_US"
	envObj, hasEnv := env.FromContext(ctx)
	if hasEnv {
		lang = envObj.Lang()
	}

	// Filter out readonly fields (like 'id', 'created_at') before processing
	filteredValues := make(map[string]interface{})
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			for fieldName, value := range values {
				// Always skip 'id' as it's the primary key and should never be updated
				if fieldName == "id" {
					continue
				}
				// Skip readonly fields
				if field, ok := modelDef.Fields()[fieldName]; ok && field.Readonly() {
					continue
				}
				filteredValues[fieldName] = value
			}
		} else {
			// No model definition, still filter out 'id'
			for fieldName, value := range values {
				if fieldName == "id" {
					continue
				}
				filteredValues[fieldName] = value
			}
		}
	} else {
		// No registry, still filter out 'id'
		for fieldName, value := range values {
			if fieldName == "id" {
				continue
			}
			filteredValues[fieldName] = value
		}
	}

	// Separate translatable fields from regular fields
	translatableValues := make(map[string]interface{})
	regularValues := make(map[string]interface{})

	if reg != nil && lang != "en_US" {
		if modelDef, ok := reg.Get(model); ok {
			for fieldName, value := range filteredValues {
				if field, ok := modelDef.Fields()[fieldName]; ok && field.Translate() {
					translatableValues[fieldName] = value
				} else {
					regularValues[fieldName] = value
				}
			}
		} else {
			regularValues = filteredValues
		}
	} else {
		regularValues = filteredValues
	}

	// Handle one2many fields (extract and process separately)
	one2manyValues := make(map[string]interface{})
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			for fieldName, value := range regularValues {
				if field, ok := modelDef.Fields()[fieldName]; ok && field.Type() == "one2many" {
					one2manyValues[fieldName] = value
					delete(regularValues, fieldName) // Remove from regular values
				}
			}
		}
	}

	// Process one2many fields for each ID
	if len(one2manyValues) > 0 {
		for _, id := range ids {
			_, err := HandleOne2manyFields(ctx, dbPool, reg, recomputeMgr, constraintValidator, model, id, one2manyValues)
			if err != nil {
				log.Warn().Err(err).Str("model", model).Int64("id", id).Msg("Failed to process one2many fields during write")
			}
		}
	}

	// Handle many2many fields
	many2manyValues := make(map[string]interface{})
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			for fieldName, value := range regularValues {
				if field, ok := modelDef.Fields()[fieldName]; ok && field.Type() == "many2many" {
					many2manyValues[fieldName] = value
					delete(regularValues, fieldName) // Remove from regular values
				}
			}
		}
	}
	if len(many2manyValues) > 0 {
		for _, id := range ids {
			_, err := HandleMany2manyFields(ctx, dbPool, reg, model, id, many2manyValues)
			if err != nil {
				log.Warn().Err(err).Str("model", model).Int64("id", id).Msg("Failed to process many2many fields during write")
			}
		}
	}

	// Add updated_at timestamp
	regularValues["updated_at"] = time.Now()

	// Convert many2one field names to column names (add _id suffix if not already present)
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			convertedValues := make(map[string]interface{})
			for fieldName, value := range regularValues {
				colName := fieldName
				if field, ok := modelDef.Fields()[fieldName]; ok && field.Type() == "many2one" {
					// Only add _id suffix if the field name doesn't already end with _id
					if !strings.HasSuffix(fieldName, "_id") {
						colName = fieldName + "_id"
					}
				}
				convertedValues[colName] = value
			}
			regularValues = convertedValues
		}
	}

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
	sql, queryArgs := builder.BuildUpdate(regularValues)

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

	// Save translations for translatable fields
	if len(translatableValues) > 0 && lang != "en_US" {
		for _, id := range ids {
			if err := translation.SaveTranslations(ctx, dbPool, model, id, translatableValues, lang); err != nil {
				log.Warn().Err(err).Int64("id", id).Str("model", model).Msg("Failed to save translations")
				// Don't fail the write operation if translation saving fails
			}
		}
	}

	// Trigger recomputation for computed fields that depend on changed fields
	if reg != nil && recomputeMgr != nil {
		if modelDef, ok := reg.Get(model); ok {
			// Mark dependents for recomputation for each changed field
			for changedField := range filteredValues {
				// Skip system fields
				if changedField == "updated_at" || changedField == "created_at" {
					continue
				}
				recomputeMgr.MarkDependents(model, changedField, ids)
			}

			// Also mark all stored computed fields for recomputation
			// This ensures fields that compute from DB queries are recalculated
			for fieldName, field := range modelDef.Fields() {
				if field.Compute() != "" && field.Store() {
					recomputeMgr.MarkForRecompute(model, fieldName, ids)
				}
			}

			// Process pending recomputations (for stored computed fields)
			if err := recomputeMgr.ProcessPending(ctx, model, table, 10); err != nil {
				log.Warn().Err(err).Msg("Failed to process pending recomputations")
				// Don't fail the write operation if recomputation fails
			}

			// Trigger recomputation on parent records (for many2one relationships)
			// This handles cases like updating order lines that should update order totals
			for fieldName, field := range modelDef.Fields() {
				if field.Type() == "many2one" && field.Relation() != "" {
					// Get parent IDs from database for the updated records
					parentIDs, err := getParentIDs(ctx, dbPool, table, fieldName, ids)
					if err != nil {
						log.Warn().Err(err).Str("field", fieldName).Msg("Failed to get parent IDs for recomputation")
						continue
					}
					if len(parentIDs) > 0 {
						// Get the parent model and trigger recomputation
						if parentModel, ok := reg.Get(field.Relation()); ok {
							parentTable := strings.ReplaceAll(parentModel.Name(), ".", "_")
							for parentFieldName, parentField := range parentModel.Fields() {
								if parentField.Compute() != "" && parentField.Store() {
									recomputeMgr.MarkForRecompute(parentModel.Name(), parentFieldName, parentIDs)
								}
							}
							if err := recomputeMgr.ProcessPending(ctx, parentModel.Name(), parentTable, 10); err != nil {
								log.Warn().Err(err).Str("parent_model", parentModel.Name()).Msg("Failed to recompute parent fields after write")
							}
						}
					}
				}
			}
		}
	}

	return nil
}

// getParentIDs gets the parent IDs for a many2one field from the database
func getParentIDs(ctx context.Context, dbPool *db.Pool, table, fieldName string, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	// Build column name (many2one fields are stored with _id suffix)
	colName := fieldName
	if !strings.HasSuffix(fieldName, "_id") {
		colName = fieldName + "_id"
	}

	// Build query to get distinct parent IDs
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}

	sql := fmt.Sprintf(`SELECT DISTINCT "%s" FROM "%s" WHERE id IN (%s) AND "%s" IS NOT NULL`,
		colName, table, strings.Join(placeholders, ", "), colName)

	rows, err := dbPool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var parentIDs []int64
	for rows.Next() {
		var parentID int64
		if err := rows.Scan(&parentID); err != nil {
			return nil, err
		}
		parentIDs = append(parentIDs, parentID)
	}

	return parentIDs, rows.Err()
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

	modelDef, ok := reg.Get(model)
	if !ok {
		return fmt.Errorf("model %s not found", model)
	}

	// Check readonly fields
	for fieldName, field := range modelDef.Fields() {
		if field.Readonly() {
			if _, exists := values[fieldName]; exists {
				return fmt.Errorf("field '%s' is readonly and cannot be updated", fieldName)
			}
		}
	}

	// Use existing validation from rest package for type checking
	// Note: Full validation happens in rest.ValidateRecord
	return nil
}
