package operations

import (
	"context"
	"database/sql/driver"
	"fmt"
	"strings"

	"godo/internal/db"
	"godo/internal/db/query"
	"godo/internal/orm/computed"
	dom "godo/internal/orm/domain"
	"godo/internal/orm/env"
	"godo/internal/orm/registry"
	"godo/internal/orm/translation"
	"godo/internal/security"
)

// Read reads records by IDs
func Read(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, table string, ids []int64, fields []string) ([]map[string]interface{}, error) {
	if len(ids) == 0 {
		return []map[string]interface{}{}, nil
	}

	// Check read permission
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		hasAccess, err := securityService.CheckAccess(ctx, model, security.PermRead, userID)
		if err != nil {
			return nil, fmt.Errorf("failed to check access: %w", err)
		}
		if !hasAccess {
			return nil, fmt.Errorf("access denied: no read permission on model %s", model)
		}
	}

	// Build SELECT query
	builder := query.NewBuilder(table)

	// Filter out non-stored computed fields from SELECT query
	var dbFields []string
	var computedFields []string
	var allFields []string // All fields (for permission checking)

	if len(fields) == 0 {
		// If no fields specified, select all stored fields
		if reg != nil {
			if modelDef, ok := reg.Get(model); ok {
				for fieldName, field := range modelDef.Fields() {
					allFields = append(allFields, fieldName)
					fieldType := field.Type()
					// Skip relation fields that don't have actual columns
					if fieldType == "one2many" || fieldType == "many2many" {
						continue
					}
					if field.Compute() != "" && !field.Store() {
						computedFields = append(computedFields, fieldName)
					} else {
						dbFields = append(dbFields, fieldName)
					}
				}
			}
		}
		if len(dbFields) == 0 {
			// Fallback to * if we can't determine fields
			builder.Select("*")
		} else {
			quotedFields := make([]string, len(dbFields))
			for i, f := range dbFields {
				// Map many2one field names to column names (add _id suffix if not already present)
				colName := f
				if reg != nil {
					if modelDef, ok := reg.Get(model); ok {
						if field, ok := modelDef.Fields()[f]; ok && field.Type() == "many2one" {
							if !strings.HasSuffix(f, "_id") {
								colName = f + "_id"
							}
						}
					}
				}
				quotedFields[i] = fmt.Sprintf(`"%s"`, colName)
			}
			builder.Select(quotedFields...)
		}
	} else {
		allFields = fields
		// Filter fields - separate computed from stored
		if reg != nil {
			if modelDef, ok := reg.Get(model); ok {
				for _, f := range fields {
					if field, ok := modelDef.Fields()[f]; ok {
						fieldType := field.Type()
						// Skip relation fields that don't have actual columns
						if fieldType == "one2many" || fieldType == "many2many" {
							continue
						}
						if field.Compute() != "" && !field.Store() {
							computedFields = append(computedFields, f)
						} else {
							dbFields = append(dbFields, f)
						}
					} else {
						dbFields = append(dbFields, f)
					}
				}
			} else {
				dbFields = fields
			}
		} else {
			dbFields = fields
		}
	}

	// Filter fields based on field-level permissions
	if hasSecurity && !security.IsSuperuser(ctx) && len(allFields) > 0 {
		userID, _ := security.GetUserID(ctx)
		accessibleFields, err := securityService.GetAccessibleFields(ctx, model, security.PermRead, userID, allFields)
		if err != nil {
			return nil, fmt.Errorf("failed to check field access: %w", err)
		}

		// Create a set of accessible fields for quick lookup
		accessibleSet := make(map[string]bool)
		for _, f := range accessibleFields {
			accessibleSet[f] = true
		}

		// Filter dbFields
		filteredDbFields := []string{}
		for _, f := range dbFields {
			if accessibleSet[f] {
				filteredDbFields = append(filteredDbFields, f)
			}
		}
		dbFields = filteredDbFields

		// Filter computedFields
		filteredComputedFields := []string{}
		for _, f := range computedFields {
			if accessibleSet[f] {
				filteredComputedFields = append(filteredComputedFields, f)
			}
		}
		computedFields = filteredComputedFields
	}

	if len(fields) == 0 {

		if len(dbFields) > 0 {
			quotedFields := make([]string, len(dbFields))
			for i, f := range dbFields {
				// Map many2one field names to column names (add _id suffix if not already present)
				colName := f
				if reg != nil {
					if modelDef, ok := reg.Get(model); ok {
						if field, ok := modelDef.Fields()[f]; ok && field.Type() == "many2one" {
							if !strings.HasSuffix(f, "_id") {
								colName = f + "_id"
							}
						}
					}
				}
				quotedFields[i] = fmt.Sprintf(`"%s"`, colName)
			}
			builder.Select(quotedFields...)
		} else {
			// Only computed fields requested - select id at minimum
			builder.Select("id")
		}
	}

	// Add WHERE clause for IDs
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}
	builder.Where(fmt.Sprintf("id IN (%s)", strings.Join(placeholders, ", ")), args...)

	// Build and execute query
	sql, queryArgs := builder.BuildSelect()

	// Execute query using read pool
	rows, err := dbPool.Query(ctx, sql, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute read query: %w", err)
	}
	defer rows.Close()

	// Get column names
	fieldDescriptions := rows.FieldDescriptions()
	columns := make([]string, len(fieldDescriptions))
	for i, fd := range fieldDescriptions {
		columns[i] = string(fd.Name)
	}

	// Collect results - PHASE 1: Scan all rows first
	results := []map[string]interface{}{}
	var recordIDs []int64
	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i, col := range columns {
			// Special handling for PostgreSQL array columns (like groups_ids in ir.ui.menu)
			// Check if this is a many2many field stored as array
			if reg != nil {
				if modelDef, ok := reg.Get(model); ok {
					if field, ok := modelDef.Fields()[col]; ok && field.Type() == "many2many" {
						// For ir.ui.menu.groups_ids, use []int64 to scan PostgreSQL INTEGER[] array
						if model == "ir.ui.menu" && col == "groups_ids" {
							var arr []int64
							valuePtrs[i] = &arr
							values[i] = &arr
							continue
						}
					}
				}
			}
			// Default: use interface{} pointer
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		// Convert to map
		record := make(map[string]interface{})
		for i, col := range columns {
			val := values[i]
			// Map column names back to field names (remove _id suffix for many2one fields)
			fieldName := col
			if reg != nil && strings.HasSuffix(col, "_id") && col != "id" {
				potentialFieldName := strings.TrimSuffix(col, "_id")
				if modelDef, ok := reg.Get(model); ok {
					if field, ok := modelDef.Fields()[potentialFieldName]; ok && field.Type() == "many2one" {
						fieldName = potentialFieldName
					}
				}
			}
			// Handle array pointers (for PostgreSQL arrays)
			if arrPtr, ok := val.(*[]int64); ok && arrPtr != nil {
				record[fieldName] = *arrPtr
				continue
			}
			// Handle pgx specific types
			if v, ok := val.(driver.Valuer); ok {
				if val, err := v.Value(); err == nil {
					record[fieldName] = val
					continue
				}
			}
			record[fieldName] = val
		}

		// Extract record ID for batch loading later
		if idVal, ok := record["id"]; ok {
			recordID := extractRecordID(idVal)
			if recordID > 0 {
				recordIDs = append(recordIDs, recordID)
			}
		}

		results = append(results, record)
	}

	// PHASE 2: Batch load relational fields (N+1 optimization)
	if reg != nil && len(results) > 0 {
		if modelDef, ok := reg.Get(model); ok {
			// Determine which one2many fields to load
			var one2manyFieldsToLoad []string
			shouldLoadOne2many := len(fields) == 0
			if len(fields) > 0 {
				for _, f := range fields {
					if field, ok := modelDef.Fields()[f]; ok && field.Type() == "one2many" {
						shouldLoadOne2many = true
						one2manyFieldsToLoad = append(one2manyFieldsToLoad, f)
					}
				}
			}
			if shouldLoadOne2many && len(one2manyFieldsToLoad) == 0 {
				// Load all one2many fields if no specific fields requested
				for fieldName, field := range modelDef.Fields() {
					if field.Type() == "one2many" {
						one2manyFieldsToLoad = append(one2manyFieldsToLoad, fieldName)
					}
				}
			}

			// Batch load one2many fields
			if len(one2manyFieldsToLoad) > 0 {
				one2manyData, _ := batchLoadOne2manyFields(ctx, dbPool, reg, model, recordIDs, one2manyFieldsToLoad)
				// Assign to records
				for i, record := range results {
					recordID := extractRecordID(record["id"])
					if recordID > 0 {
						for fieldName, fieldData := range one2manyData {
							if relatedRecords, ok := fieldData[recordID]; ok && len(relatedRecords) > 0 {
								results[i][fieldName] = relatedRecords
							}
						}
					}
				}
			}

			// Determine which many2many fields to load
			var many2manyFieldsToLoad []string
			shouldLoadMany2many := len(fields) == 0
			if len(fields) > 0 {
				for _, f := range fields {
					if field, ok := modelDef.Fields()[f]; ok && field.Type() == "many2many" {
						shouldLoadMany2many = true
						// Skip ir.ui.menu.groups_ids - stored as PostgreSQL array, already loaded
						if !(model == "ir.ui.menu" && f == "groups_ids") {
							many2manyFieldsToLoad = append(many2manyFieldsToLoad, f)
						}
					}
				}
			}
			if shouldLoadMany2many && len(many2manyFieldsToLoad) == 0 {
				// Load all many2many fields if no specific fields requested
				for fieldName, field := range modelDef.Fields() {
					if field.Type() == "many2many" {
						// Skip ir.ui.menu.groups_ids - stored as PostgreSQL array
						if !(model == "ir.ui.menu" && fieldName == "groups_ids") {
							many2manyFieldsToLoad = append(many2manyFieldsToLoad, fieldName)
						}
					}
				}
			}

			// Batch load many2many fields (including res.users.groups_ids)
			if len(many2manyFieldsToLoad) > 0 {
				many2manyData, _ := batchLoadMany2manyFields(ctx, dbPool, reg, model, recordIDs, many2manyFieldsToLoad)
				// Assign to records
				for i, record := range results {
					recordID := extractRecordID(record["id"])
					if recordID > 0 {
						for fieldName, fieldData := range many2manyData {
							if relatedIDs, ok := fieldData[recordID]; ok && len(relatedIDs) > 0 {
								results[i][fieldName] = relatedIDs
							}
						}
					}
				}
			}
		}
	}

	// PHASE 3: Compute non-stored computed fields
	for i, record := range results {
		recordID := extractRecordID(record["id"])
		if recordID == 0 {
			continue
		}

		// Compute non-stored computed fields on-the-fly
		if reg != nil && len(computedFields) > 0 {
			if modelDef, ok := reg.Get(model); ok {
				methodRegistry := computed.GetMethodRegistry()
				for _, fieldName := range computedFields {
					field, ok := modelDef.Fields()[fieldName]
					if !ok {
						continue
					}
					if field.Compute() != "" && !field.Store() {
						computeFunc, ok := methodRegistry.Get(model, fieldName)
						if !ok {
							continue
						}
						if value, err := computeFunc(ctx, recordID, record); err == nil {
							results[i][fieldName] = value
						}
					}
				}
			}
		}

		// Also compute computed fields if no fields were specified (compute all)
		if reg != nil {
			if modelDef, ok := reg.Get(model); ok {
				methodRegistry := computed.GetMethodRegistry()
				for fieldName, field := range modelDef.Fields() {
					alreadyComputed := false
					for _, cf := range computedFields {
						if cf == fieldName {
							alreadyComputed = true
							break
						}
					}
					if alreadyComputed {
						continue
					}

					shouldCompute := len(fields) == 0
					if len(fields) > 0 {
						for _, f := range fields {
							if f == fieldName {
								shouldCompute = true
								break
							}
						}
					}

					if shouldCompute && field.Compute() != "" && !field.Store() {
						computeFunc, ok := methodRegistry.Get(model, fieldName)
						if !ok {
							continue
						}
						if value, err := computeFunc(ctx, recordID, record); err == nil {
							results[i][fieldName] = value
						}
					}
				}
			}
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	// Translate translatable fields
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			// Get language from environment
			lang := "en_US"
			envObj, hasEnv := env.FromContext(ctx)
			if hasEnv {
				lang = envObj.Lang()
			}

			// Collect translatable fields
			translatableFields := make(map[string]bool)
			for fieldName, field := range modelDef.Fields() {
				if field.Translate() {
					translatableFields[fieldName] = true
				}
			}

			// Translate fields if there are any translatable fields and language is not en_US
			if len(translatableFields) > 0 && lang != "en_US" {
				// Use translation helper for all records at once
				if err := translation.TranslateFields(ctx, dbPool, model, results, lang); err != nil {
					// Log error but don't fail the read operation
					// Translation errors are non-critical
				}
			}
		}
	}

	return results, nil
}

// loadOne2manyField loads related records for a one2many field
func loadOne2manyField(
	ctx context.Context,
	dbPool *db.Pool,
	reg *registry.Registry,
	parentModel string,
	fieldName string,
	field *registry.Field,
	parentID int64,
) ([]map[string]interface{}, error) {
	// Get relation model
	relationModel := field.Relation()
	if relationModel == "" {
		return nil, fmt.Errorf("one2many field %s has no relation", fieldName)
	}

	// Find inverse field (many2one field in relation model that points back to parent)
	inverseFieldName := inferInverseFieldNameForRead(fieldName)

	relationModelDef, ok := reg.Get(relationModel)
	if !ok {
		return nil, fmt.Errorf("relation model %s not found", relationModel)
	}

	// Verify inverse field exists
	inverseField, ok := relationModelDef.Fields()[inverseFieldName]
	if !ok {
		return nil, fmt.Errorf("inverse field %s not found in model %s", inverseFieldName, relationModel)
	}

	if inverseField.Type() != "many2one" {
		return nil, fmt.Errorf("inverse field %s must be many2one, got %s", inverseFieldName, inverseField.Type())
	}

	// Query related records
	table := relationModelDef.Table()
	query := fmt.Sprintf(`SELECT * FROM "%s" WHERE "%s" = $1 ORDER BY id`, table, inverseFieldName)

	rows, err := dbPool.Query(ctx, query, parentID)
	if err != nil {
		return nil, fmt.Errorf("failed to query one2many records: %w", err)
	}
	defer rows.Close()

	// Get column names
	fieldDescriptions := rows.FieldDescriptions()
	columns := make([]string, len(fieldDescriptions))
	for i, fd := range fieldDescriptions {
		columns[i] = string(fd.Name)
	}

	// Collect results
	var results []map[string]interface{}
	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan one2many record: %w", err)
		}

		// Convert to map
		record := make(map[string]interface{})
		for i, col := range columns {
			val := values[i]
			// Handle pgx specific types
			if v, ok := val.(driver.Valuer); ok {
				if val, err := v.Value(); err == nil {
					record[col] = val
					continue
				}
			}
			record[col] = val
		}

		results = append(results, record)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating one2many rows: %w", err)
	}

	return results, nil
}

// inferInverseFieldNameForRead infers the inverse field name from one2many field name
// Convention: "line_ids" -> "order_id", "tag_ids" -> "tag_id"
func inferInverseFieldNameForRead(fieldName string) string {
	// Remove _ids suffix and add _id
	if len(fieldName) > 4 && fieldName[len(fieldName)-4:] == "_ids" {
		return fieldName[:len(fieldName)-4] + "_id"
	}
	// Fallback: just add _id
	return fieldName + "_id"
}

// loadMany2manyField loads related record IDs for a many2many field from junction table
func loadMany2manyField(
	ctx context.Context,
	dbPool *db.Pool,
	model string,
	fieldName string,
	field *registry.Field,
	recordID int64,
) ([]int64, error) {
	// Get relation model
	relationModel := field.Relation()
	if relationModel == "" {
		return nil, fmt.Errorf("many2many field %s has no relation", fieldName)
	}

	// Get junction table name
	junctionTable := getJunctionTableNameForRead(model, relationModel, fieldName)

	// Query related IDs from junction table
	// Try multiple patterns to handle different junction table structures
	query1 := fmt.Sprintf(`SELECT "second_id" FROM "%s" WHERE "first_id" = $1`, junctionTable)
	rows, err := dbPool.Query(ctx, query1, recordID)
	if err != nil {
		// Try alternative pattern
		query2 := fmt.Sprintf(`SELECT id2 FROM "%s" WHERE id1 = $1`, junctionTable)
		rows, err = dbPool.Query(ctx, query2, recordID)
		if err != nil {
			// Try reverse pattern
			query3 := fmt.Sprintf(`SELECT "first_id" FROM "%s" WHERE "second_id" = $1`, junctionTable)
			rows, err = dbPool.Query(ctx, query3, recordID)
			if err != nil {
				query4 := fmt.Sprintf(`SELECT id1 FROM "%s" WHERE id2 = $1`, junctionTable)
				rows, err = dbPool.Query(ctx, query4, recordID)
				if err != nil {
					// Special case: res.users groups_ids uses res_groups_users_rel
					if model == "res.users" && fieldName == "groups_ids" {
						query5 := "SELECT gid FROM res_groups_users_rel WHERE uid = $1"
						rows, err = dbPool.Query(ctx, query5, recordID)
						if err != nil {
							return nil, fmt.Errorf("failed to query many2many records: %w", err)
						}
					} else {
						return nil, fmt.Errorf("failed to query many2many records: %w", err)
					}
				}
			}
		}
	}
	defer rows.Close()

	var relatedIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan many2many record ID: %w", err)
		}
		relatedIDs = append(relatedIDs, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating many2many rows: %w", err)
	}

	return relatedIDs, nil
}

// getJunctionTableNameForRead generates junction table name for many2many relationship
func getJunctionTableNameForRead(model1, model2, fieldName string) string {
	// Use field name to make it unique: model_field_rel
	// e.g., res_users_groups_ids_rel
	table1 := strings.ReplaceAll(model1, ".", "_")
	table2 := strings.ReplaceAll(model2, ".", "_")
	fieldNameClean := strings.ReplaceAll(fieldName, ".", "_")
	return fmt.Sprintf("%s_%s_%s_rel", table1, table2, fieldNameClean)
}

// buildInClause builds an IN clause with numbered placeholders starting at startIdx
// Returns the clause "(val IN ($1, $2, ...))" and args slice
func buildInClause(ids []int64, startIdx int) (string, []interface{}) {
	if len(ids) == 0 {
		return "", nil
	}
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = fmt.Sprintf("$%d", startIdx+i)
		args[i] = id
	}
	return strings.Join(placeholders, ", "), args
}

// extractRecordID extracts int64 ID from various types
func extractRecordID(idVal interface{}) int64 {
	switch v := idVal.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	case int32:
		return int64(v)
	}
	return 0
}

// batchLoadOne2manyFields loads one2many relations for multiple records in a single query
// Returns a map: fieldName -> parentID -> []relatedRecords
func batchLoadOne2manyFields(
	ctx context.Context,
	dbPool *db.Pool,
	reg *registry.Registry,
	model string,
	recordIDs []int64,
	fieldsToLoad []string,
) (map[string]map[int64][]map[string]interface{}, error) {
	result := make(map[string]map[int64][]map[string]interface{})

	if len(recordIDs) == 0 || len(fieldsToLoad) == 0 {
		return result, nil
	}

	modelDef, ok := reg.Get(model)
	if !ok {
		return result, nil
	}

	for _, fieldName := range fieldsToLoad {
		field, ok := modelDef.Fields()[fieldName]
		if !ok || field.Type() != "one2many" {
			continue
		}

		// Get relation model
		relationModel := field.Relation()
		if relationModel == "" {
			continue
		}

		relationModelDef, ok := reg.Get(relationModel)
		if !ok {
			continue
		}

		// Find inverse field
		inverseFieldName := inferInverseFieldNameForRead(fieldName)
		inverseField, ok := relationModelDef.Fields()[inverseFieldName]
		if !ok || inverseField.Type() != "many2one" {
			continue
		}

		// Build batch query
		table := relationModelDef.Table()
		inClause, args := buildInClause(recordIDs, 1)
		if inClause == "" {
			continue
		}

		query := fmt.Sprintf(`SELECT * FROM "%s" WHERE "%s" IN (%s) ORDER BY "%s", id`,
			table, inverseFieldName, inClause, inverseFieldName)

		rows, err := dbPool.Query(ctx, query, args...)
		if err != nil {
			// Log and continue - don't fail the whole read
			continue
		}

		// Get column names
		fieldDescriptions := rows.FieldDescriptions()
		columns := make([]string, len(fieldDescriptions))
		for i, fd := range fieldDescriptions {
			columns[i] = string(fd.Name)
		}

		// Initialize result map for this field
		fieldResults := make(map[int64][]map[string]interface{})

		// Process rows and group by parent ID
		for rows.Next() {
			values := make([]interface{}, len(columns))
			valuePtrs := make([]interface{}, len(columns))
			for i := range values {
				valuePtrs[i] = &values[i]
			}

			if err := rows.Scan(valuePtrs...); err != nil {
				rows.Close()
				continue
			}

			// Convert to map
			record := make(map[string]interface{})
			var parentID int64
			for i, col := range columns {
				val := values[i]
				// Handle pgx specific types
				if v, ok := val.(driver.Valuer); ok {
					if val, err := v.Value(); err == nil {
						record[col] = val
						if col == inverseFieldName {
							parentID = extractRecordID(val)
						}
						continue
					}
				}
				record[col] = val
				if col == inverseFieldName {
					parentID = extractRecordID(val)
				}
			}

			if parentID > 0 {
				fieldResults[parentID] = append(fieldResults[parentID], record)
			}
		}
		rows.Close()

		result[fieldName] = fieldResults
	}

	return result, nil
}

// batchLoadMany2manyFields loads many2many relations for multiple records in a single query
// Returns a map: fieldName -> parentID -> []relatedIDs
func batchLoadMany2manyFields(
	ctx context.Context,
	dbPool *db.Pool,
	reg *registry.Registry,
	model string,
	recordIDs []int64,
	fieldsToLoad []string,
) (map[string]map[int64][]int64, error) {
	result := make(map[string]map[int64][]int64)

	if len(recordIDs) == 0 || len(fieldsToLoad) == 0 {
		return result, nil
	}

	modelDef, ok := reg.Get(model)
	if !ok {
		return result, nil
	}

	for _, fieldName := range fieldsToLoad {
		field, ok := modelDef.Fields()[fieldName]
		if !ok || field.Type() != "many2many" {
			continue
		}

		// Skip PostgreSQL array-stored fields (like ir.ui.menu.groups_ids)
		if model == "ir.ui.menu" && fieldName == "groups_ids" {
			continue
		}

		// Get relation model
		relationModel := field.Relation()
		if relationModel == "" {
			continue
		}

		// Special case for res.users.groups_ids
		if model == "res.users" && fieldName == "groups_ids" {
			inClause, args := buildInClause(recordIDs, 1)
			if inClause == "" {
				continue
			}

			query := fmt.Sprintf("SELECT uid, gid FROM res_groups_users_rel WHERE uid IN (%s)", inClause)
			rows, err := dbPool.Query(ctx, query, args...)
			if err != nil {
				continue
			}

			fieldResults := make(map[int64][]int64)
			for rows.Next() {
				var uid, gid int64
				if err := rows.Scan(&uid, &gid); err == nil {
					fieldResults[uid] = append(fieldResults[uid], gid)
				}
			}
			rows.Close()

			result[fieldName] = fieldResults
			continue
		}

		// Generic junction table lookup
		junctionTable := getJunctionTableNameForRead(model, relationModel, fieldName)
		inClause, args := buildInClause(recordIDs, 1)
		if inClause == "" {
			continue
		}

		// Try different column naming patterns
		columnPatterns := []struct{ parentCol, relatedCol string }{
			{"first_id", "second_id"},
			{"id1", "id2"},
			{"second_id", "first_id"}, // reverse
			{"id2", "id1"},            // reverse
		}

		var fieldResults map[int64][]int64
		for _, pattern := range columnPatterns {
			query := fmt.Sprintf(`SELECT "%s", "%s" FROM "%s" WHERE "%s" IN (%s)`,
				pattern.parentCol, pattern.relatedCol, junctionTable, pattern.parentCol, inClause)

			rows, err := dbPool.Query(ctx, query, args...)
			if err != nil {
				continue
			}

			fieldResults = make(map[int64][]int64)
			for rows.Next() {
				var parentID, relatedID int64
				if err := rows.Scan(&parentID, &relatedID); err == nil {
					fieldResults[parentID] = append(fieldResults[parentID], relatedID)
				}
			}
			rows.Close()

			if len(fieldResults) > 0 {
				break
			}
		}

		if fieldResults != nil {
			result[fieldName] = fieldResults
		}
	}

	return result, nil
}

// ReadOne reads a single record by ID
func ReadOne(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, table string, id int64, fields []string) (map[string]interface{}, error) {
	records, err := Read(ctx, dbPool, reg, model, table, []int64{id}, fields)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("record %d not found", id)
	}
	return records[0], nil
}

// ReadGroup reads and groups records with optional pagination
// limit and offset are applied at the SQL level for efficient server-side pagination
func ReadGroup(ctx context.Context, dbPool *db.Pool, model string, table string, domain interface{}, groupBy []string, aggregates map[string]string, orderBy string, limit int, offset int) ([]map[string]interface{}, int, error) {
	builder := query.NewBuilder(table)

	// Parse domain if provided
	if domain != nil {
		// Convert domain to Domain type
		var domDomain dom.Domain
		switch d := domain.(type) {
		case dom.Domain:
			domDomain = d
		case []interface{}:
			domDomain = dom.Domain(d)
		default:
			// Try to convert to Domain
			if domainSlice, ok := domain.([]interface{}); ok {
				domDomain = dom.Domain(domainSlice)
			}
		}

		if len(domDomain) > 0 {
			where, args, err := dom.Parse(domDomain, table)
			if err != nil {
				return nil, 0, fmt.Errorf("failed to parse domain: %w", err)
			}
			if where != "" {
				builder.Where(where, args...)
			}
		}
	}

	// Add GROUP BY
	if len(groupBy) > 0 {
		quotedGroups := make([]string, len(groupBy))
		for i, g := range groupBy {
			quotedGroups[i] = fmt.Sprintf(`"%s"`, g)
		}
		builder.GroupBy(quotedGroups...)
	}

	// Build SELECT columns
	selectCols := make([]string, 0)

	// Always include grouped fields first
	if len(groupBy) > 0 {
		for _, g := range groupBy {
			selectCols = append(selectCols, fmt.Sprintf(`"%s"`, g))
		}
	}

	// Add aggregates
	for field, agg := range aggregates {
		selectCols = append(selectCols, fmt.Sprintf("%s(%s) as %s_%s", agg, field, agg, field))
	}

	if len(selectCols) > 0 {
		builder.Select(selectCols...)
	} else {
		// Default: select all
		builder.Select("*")
	}

	// Add ORDER BY
	if orderBy != "" {
		parts := splitOrderBy(orderBy)
		for _, part := range parts {
			field, direction := parseOrderPart(part)
			builder.OrderBy(field, direction)
		}
	}

	// First, get the total count without LIMIT/OFFSET
	countBuilder := query.NewBuilder(table)
	if domain != nil {
		var domDomain dom.Domain
		switch d := domain.(type) {
		case dom.Domain:
			domDomain = d
		case []interface{}:
			domDomain = dom.Domain(d)
		}
		if len(domDomain) > 0 {
			where, args, err := dom.Parse(domDomain, table)
			if err == nil && where != "" {
				countBuilder.Where(where, args...)
			}
		}
	}
	if len(groupBy) > 0 {
		quotedGroups := make([]string, len(groupBy))
		for i, g := range groupBy {
			quotedGroups[i] = fmt.Sprintf(`"%s"`, g)
		}
		countBuilder.GroupBy(quotedGroups...)
	}
	countBuilder.Select("1")
	countSQL, countArgs := countBuilder.BuildSelect()
	// Wrap in COUNT to get total groups
	countSQL = fmt.Sprintf("SELECT COUNT(*) FROM (%s) AS subquery", countSQL)
	var totalCount int
	if err := dbPool.QueryRow(ctx, countSQL, countArgs...).Scan(&totalCount); err != nil {
		// If count fails, continue without it
		totalCount = 0
	}

	// Add LIMIT and OFFSET for pagination
	if limit > 0 {
		builder.Limit(limit)
	}
	if offset > 0 {
		builder.Offset(offset)
	}

	// Build query
	sql, args := builder.BuildSelect()

	// Execute query
	rows, err := dbPool.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to execute read_group query: %w", err)
	}
	defer rows.Close()

	// Get column names from field descriptions (pgx.Rows uses FieldDescriptions, not Columns)
	fieldDescriptions := rows.FieldDescriptions()
	columns := make([]string, len(fieldDescriptions))
	for i, fd := range fieldDescriptions {
		columns[i] = string(fd.Name)
	}

	// Scan results
	results := []map[string]interface{}{}
	for rows.Next() {
		// Create slice to hold values
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, 0, fmt.Errorf("failed to scan row: %w", err)
		}

		// Build map from columns and values
		record := make(map[string]interface{})
		for i, col := range columns {
			record[col] = values[i]
		}
		results = append(results, record)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("error iterating rows: %w", err)
	}

	return results, totalCount, nil
}
