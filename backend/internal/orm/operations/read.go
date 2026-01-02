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
				quotedFields[i] = fmt.Sprintf(`"%s"`, f)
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
				quotedFields[i] = fmt.Sprintf(`"%s"`, f)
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

	// Collect results
	results := []map[string]interface{}{}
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
			// Handle array pointers (for PostgreSQL arrays)
			if arrPtr, ok := val.(*[]int64); ok && arrPtr != nil {
				record[col] = *arrPtr
				continue
			}
			// Handle pgx specific types
			if v, ok := val.(driver.Valuer); ok {
				if val, err := v.Value(); err == nil {
					record[col] = val
					continue
				}
			}
			record[col] = val
		}

		// Load one2many fields if requested or if no fields specified
		if reg != nil {
			if modelDef, ok := reg.Get(model); ok {
				var recordID int64
				if idVal, ok := record["id"]; ok {
					switch v := idVal.(type) {
					case int64:
						recordID = v
					case int:
						recordID = int64(v)
					case float64:
						recordID = int64(v)
					}
				}

				if recordID > 0 {
					// Check if we should load one2many fields
					shouldLoadOne2many := len(fields) == 0 // Load all if no fields specified
					if len(fields) > 0 {
						// Check if any one2many field is requested
						for _, f := range fields {
							if field, ok := modelDef.Fields()[f]; ok && field.Type() == "one2many" {
								shouldLoadOne2many = true
								break
							}
						}
					}

					if shouldLoadOne2many {
						// Load all one2many fields
						for fieldName, field := range modelDef.Fields() {
							if field.Type() == "one2many" {
								// Skip if specific fields requested and this field not in list
								if len(fields) > 0 {
									found := false
									for _, f := range fields {
										if f == fieldName {
											found = true
											break
										}
									}
									if !found {
										continue
									}
								}

								// Load related records
								relatedRecords, err := loadOne2manyField(ctx, dbPool, reg, model, fieldName, field, recordID)
								if err == nil && len(relatedRecords) > 0 {
									record[fieldName] = relatedRecords
								}
							}
						}
					}

					// Check if we should load many2many fields
					shouldLoadMany2many := len(fields) == 0 // Load all if no fields specified
					if len(fields) > 0 {
						// Check if any many2many field is requested
						for _, f := range fields {
							if field, ok := modelDef.Fields()[f]; ok && field.Type() == "many2many" {
								shouldLoadMany2many = true
								break
							}
						}
					}

					if shouldLoadMany2many {
						// Load all many2many fields
						for fieldName, field := range modelDef.Fields() {
							if field.Type() == "many2many" {
								// Skip if specific fields requested and this field not in list
								if len(fields) > 0 {
									found := false
									for _, f := range fields {
										if f == fieldName {
											found = true
											break
										}
									}
									if !found {
										continue
									}
								}

								// Special case: ir.ui.menu.groups_ids is stored as PostgreSQL INTEGER[] array, not a junction table
								// It's already loaded during the initial SELECT, so skip junction table loading
								if model == "ir.ui.menu" && fieldName == "groups_ids" {
									// Value is already in the record from the initial SELECT
									continue
								}

								// Load related IDs from junction table
								relatedIDs, err := loadMany2manyField(ctx, dbPool, model, fieldName, field, recordID)
								if err == nil && len(relatedIDs) > 0 {
									record[fieldName] = relatedIDs
								}
							}
						}
					}
				}
			}
		}

		// For res.users, load groups_ids from many-to-many table
		if model == "res.users" {
			if idVal, ok := record["id"]; ok {
				var userID int64
				switch v := idVal.(type) {
				case int64:
					userID = v
				case int:
					userID = int64(v)
				case float64:
					userID = int64(v)
				}
				if userID > 0 {
					groupsQuery := "SELECT gid FROM res_groups_users_rel WHERE uid = $1"
					groupRows, err := dbPool.Query(ctx, groupsQuery, userID)
					if err == nil {
						var groupIDs []int64
						for groupRows.Next() {
							var gid int64
							if err := groupRows.Scan(&gid); err == nil {
								groupIDs = append(groupIDs, gid)
							}
						}
						groupRows.Close()
						if len(groupIDs) > 0 {
							record["groups_ids"] = groupIDs
						}
					}
				}
			}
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
						var recordID int64
						if idVal, ok := record["id"]; ok {
							switch v := idVal.(type) {
							case int64:
								recordID = v
							case int:
								recordID = int64(v)
							case float64:
								recordID = int64(v)
							}
						}
						if recordID > 0 {
							if value, err := computeFunc(ctx, recordID, record); err == nil {
								record[fieldName] = value
							}
						}
					}
				}
			}
		}

		// Also compute computed fields if no fields were specified (compute all)
		// This ensures all computed fields are computed even if not explicitly requested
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
						var recordID int64
						if idVal, ok := record["id"]; ok {
							switch v := idVal.(type) {
							case int64:
								recordID = v
							case int:
								recordID = int64(v)
							case float64:
								recordID = int64(v)
							}
						}
						if recordID > 0 {
							if value, err := computeFunc(ctx, recordID, record); err == nil {
								record[fieldName] = value
							}
						}
					}
				}
			}
		}

		results = append(results, record)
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

// ReadGroup reads and groups records
func ReadGroup(ctx context.Context, dbPool *db.Pool, model string, table string, domain interface{}, groupBy []string, aggregates map[string]string, orderBy string) ([]map[string]interface{}, error) {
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
				return nil, fmt.Errorf("failed to parse domain: %w", err)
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

	// Add aggregates
	selectCols := make([]string, 0)
	for field, agg := range aggregates {
		selectCols = append(selectCols, fmt.Sprintf("%s(%s) as %s_%s", agg, field, agg, field))
	}
	if len(selectCols) > 0 {
		builder.Select(selectCols...)
	} else if len(groupBy) > 0 {
		// If grouping but no aggregates, select the grouped fields
		for _, g := range groupBy {
			selectCols = append(selectCols, fmt.Sprintf(`"%s"`, g))
		}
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

	// Build query
	sql, args := builder.BuildSelect()

	// Execute query
	rows, err := dbPool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute read_group query: %w", err)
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
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		// Build map from columns and values
		record := make(map[string]interface{})
		for i, col := range columns {
			record[col] = values[i]
		}
		results = append(results, record)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	return results, nil
}
