package operations

import (
	"context"
	"database/sql/driver"
	"fmt"
	"strings"

	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/db/query"
	"github.com/odoo-core/platform/internal/orm/computed"
	"github.com/odoo-core/platform/internal/orm/registry"
	"github.com/odoo-core/platform/internal/security"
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
	
	if len(fields) == 0 {
		// If no fields specified, select all stored fields
		if reg != nil {
			if modelDef, err := reg.Get(model); err == nil {
				for fieldName, field := range modelDef.Fields {
					if field.Compute != "" && !field.Store {
						// Non-stored computed field - compute later
						computedFields = append(computedFields, fieldName)
					} else {
						// Regular field or stored computed field - select from DB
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
		// Filter fields - separate computed from stored
		if reg != nil {
			if modelDef, err := reg.Get(model); err == nil {
				for _, f := range fields {
					if field, ok := modelDef.Fields[f]; ok {
						if field.Compute != "" && !field.Store {
							// Non-stored computed field
							computedFields = append(computedFields, f)
						} else {
							// Regular field or stored computed field
							dbFields = append(dbFields, f)
						}
					} else {
						// Unknown field - try to select it (will fail if doesn't exist)
						dbFields = append(dbFields, f)
					}
				}
			} else {
				// Model not found in registry - select all requested fields
				dbFields = fields
			}
		} else {
			// No registry - select all requested fields
			dbFields = fields
		}
		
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
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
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
			modelDef, err := reg.Get(model)
			if err == nil {
				methodRegistry := computed.GetMethodRegistry()
				for _, fieldName := range computedFields {
					field, ok := modelDef.Fields[fieldName]
					if !ok {
						continue
					}
					
					// Compute non-stored computed fields
					if field.Compute != "" && !field.Store {
						computeFunc, ok := methodRegistry.Get(model, fieldName)
						if !ok {
							// Compute method not registered - this is expected for some computed fields
							// that don't have compute methods registered yet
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
							value, err := computeFunc(ctx, recordID, record)
							if err == nil {
								record[fieldName] = value
							}
							// Silently ignore errors - field computation failed
						}
					}
				}
			}
		}
		
		// Also compute computed fields if no fields were specified (compute all)
		// This ensures all computed fields are computed even if not explicitly requested
		if reg != nil {
			modelDef, err := reg.Get(model)
			if err == nil {
				methodRegistry := computed.GetMethodRegistry()
				for fieldName, field := range modelDef.Fields {
					// Skip if already computed above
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
					
					// Compute non-stored computed fields
					// If fields were specified, only compute if requested
					// If no fields specified, compute all
					shouldCompute := len(fields) == 0
					if len(fields) > 0 {
						for _, f := range fields {
							if f == fieldName {
								shouldCompute = true
								break
							}
						}
					}
					
					if shouldCompute && field.Compute != "" && !field.Store {
						computeFunc, ok := methodRegistry.Get(model, fieldName)
						if !ok {
							// Compute method not registered - skip silently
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
							value, err := computeFunc(ctx, recordID, record)
							if err == nil {
								record[fieldName] = value
							}
							// Silently ignore errors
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

	return results, nil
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
	// TODO: Implement domain parsing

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

	// Note: Placeholder
	_ = sql
	_ = args

	// TODO: Execute query
	return []map[string]interface{}{}, nil
}

