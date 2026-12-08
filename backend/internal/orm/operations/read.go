package operations

import (
	"context"
	"database/sql/driver"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/db/query"
	"github.com/buya-v/godo/internal/orm/company"
	"github.com/buya-v/godo/internal/orm/computed"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/orm/translation"
	"github.com/buya-v/godo/internal/security"
)

// inlineIDListLimit is the point past which Read binds its id list as a single
// array parameter rather than one placeholder per id, mirroring the same
// threshold in the domain parser.
const inlineIDListLimit = 100

// implicitReadFields is every field a caller may name in a read projection
// even though the registry does not declare it. id is the primary key Read
// always selects; display_name is Odoo's magic name field, present on every
// model (its fallback is the record id) though godo only registers a compute
// for some of them. Any other name must be declared by the model, or the
// caller has mistyped it.
var implicitReadFields = map[string]bool{
	"id":           true,
	"display_name": true,
}

// LabelReadFields is the projection the ORM's own relation-label lookups use:
// display_name, plus name only when the model declares it. It exists because a
// read now refuses an undeclared field, and a relation's target need not have a
// name column (the reference labels it with display_name alone).
func LabelReadFields(modelDef *registry.Model) []string {
	if modelDef == nil {
		return nil
	}
	fields := []string{"display_name"}
	if _, ok := modelDef.Fields()["name"]; ok {
		fields = append(fields, "name")
	}
	return fields
}

// numericJSONValue converts a pgtype.Numeric scan value to float64 so float and
// monetary fields marshal as JSON numbers, matching Odoo. pgtype.Numeric
// implements driver.Valuer, whose Value() renders decimal text; without this
// conversion that text reaches json.Marshal as a Go string ("18.00") and breaks
// Odoo clients doing arithmetic on the result. Every NUMERIC column in godo
// maps to an Odoo float/monetary field, so the conversion is unambiguous.
func numericJSONValue(val interface{}) (interface{}, bool) {
	numeric, ok := val.(pgtype.Numeric)
	if !ok || !numeric.Valid {
		return nil, false
	}
	f, err := numeric.Float64Value()
	if err != nil || !f.Valid {
		return nil, false
	}
	return f.Float64, true
}

// Read reads records by IDs
func Read(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, table string, ids []int64, fields []string) ([]map[string]interface{}, error) {
	if len(ids) == 0 {
		return []map[string]interface{}{}, nil
	}

	// A caller who knows an id must not read a record that a record rule hides
	// from them, exactly as the reference refuses it (SEC-002c). The same check
	// covers REST, JSON-RPC and method calls because they all enter through Read.
	if err := RequireRecordRules(ctx, dbPool, model, table, ids); err != nil {
		return nil, err
	}
	// A message, follower, activity or attachment is readable only through a
	// readable parent document, also when the caller asks for it by id.
	if err := RequireParentAccess(ctx, dbPool, model, table, ids, ParentRead); err != nil {
		return nil, err
	}

	// Note: Model-level read permission is checked by the API handler before calling Read.
	// We skip the redundant check here to avoid duplicate DB queries.
	// Field-level access filtering is still applied below.
	securityService, hasSecurity := security.FromContext(ctx)

	// Build SELECT query
	builder := query.NewBuilder(table)

	var allFields []string
	var modelDef *registry.Model
	var modelDefFound bool
	if reg != nil {
		modelDef, modelDefFound = reg.Get(model)
	}

	// Mirror the company scope that Search/Count/Exists already enforce: a direct
	// read of a known id (REST GET /:model/:id, JSON-RPC read/web_read/name_get)
	// must not bypass multi-company isolation. Only models that actually register
	// a company_id field are scoped; global catalogs and metadata models without
	// a company column are left untouched.
	var companyScopeIDs []int64
	if modelDefFound {
		if _, hasCompanyField := modelDef.Fields()["company_id"]; hasCompanyField {
			if envObj, hasEnv := env.FromContext(ctx); hasEnv && !isGlobalModel(model) {
				companyScopeIDs = envObj.ReadScope()
			}
		}
	}

	// Determine candidate fields
	if len(fields) == 0 {
		if modelDefFound {
			for fieldName := range modelDef.Fields() {
				allFields = append(allFields, fieldName)
			}
		}
	} else {
		allFields = fields
	}

	// A field the model does not declare is a caller error, not an empty
	// result. The reference raises ValueError("Invalid field '<f>' on model
	// '<model>'") instead of dropping the name; refusing it here keeps a
	// mistyped projection from looking byte-identical to a read of the fields
	// that do exist, so a client can tell "does not exist" from "is empty".
	// display_name and id are implicit on every model. Field-level access
	// (SEC-003) is a separate concern applied below: a declared field the
	// caller may not see stays in the projection and is filtered by
	// accessibleSet, never refused as unknown.
	if modelDefFound && len(fields) > 0 {
		for _, f := range fields {
			if _, declared := modelDef.Fields()[f]; declared || implicitReadFields[f] {
				continue
			}
			return nil, &ClassifiedError{
				Class:   OdooValueError,
				Message: "Invalid field '" + f + "' on model '" + model + "'",
			}
		}
	}

	// Evaluate field-level security permissions
	var accessibleSet map[string]bool
	if hasSecurity && !security.IsSuperuser(ctx) && len(allFields) > 0 {
		userID, _ := security.GetUserID(ctx)
		accessibleFields, err := securityService.GetAccessibleFields(ctx, model, security.PermRead, userID, allFields)
		if err != nil {
			return nil, fmt.Errorf("failed to check field access: %w", err)
		}

		accessibleSet = make(map[string]bool, len(accessibleFields)+1)
		for _, f := range accessibleFields {
			accessibleSet[f] = true
		}
		// id identifies the row and is always returned, as in the reference.
		// It is rarely in the requested list, so the filter below used to
		// strip it from every non-superuser read: search_read(fields=["name"])
		// answered [{"name": ...}] with no way to tell the rows apart.
		accessibleSet["id"] = true
	}

	// Separate fields into dbFields, computedFields, one2manyFields, many2manyFields
	var dbFields []string
	var computedFields []string
	var one2manyFields []string
	var many2manyFields []string
	// delegatedFields maps a parent model to fields read through _inherits
	// delegation rather than from the child table.
	delegatedFields := make(map[string][]string)

	if len(fields) == 0 {
		if modelDefFound {
			for fieldName, field := range modelDef.Fields() {
				if accessibleSet != nil && !accessibleSet[fieldName] {
					continue
				}
				if parent, delegated := modelDef.DelegatedParent(fieldName); delegated {
					delegatedFields[parent] = append(delegatedFields[parent], fieldName)
					continue
				}
				fieldType := field.Type()
				if fieldType == "one2many" {
					one2manyFields = append(one2manyFields, fieldName)
				} else if fieldType == "many2many" {
					many2manyFields = append(many2manyFields, fieldName)
				} else if field.Compute() != "" && !field.Store() {
					computedFields = append(computedFields, fieldName)
				} else {
					dbFields = append(dbFields, fieldName)
				}
			}
		}
	} else {
		for _, f := range fields {
			if accessibleSet != nil && !accessibleSet[f] {
				continue
			}
			if modelDefFound {
				if field, ok := modelDef.Fields()[f]; ok {
					if parent, delegated := modelDef.DelegatedParent(f); delegated {
						delegatedFields[parent] = append(delegatedFields[parent], f)
						continue
					}
					fieldType := field.Type()
					if fieldType == "one2many" {
						one2manyFields = append(one2manyFields, f)
					} else if fieldType == "many2many" {
						many2manyFields = append(many2manyFields, f)
					} else if field.Compute() != "" && !field.Store() {
						computedFields = append(computedFields, f)
					} else {
						dbFields = append(dbFields, f)
					}
				} else {
					dbFields = append(dbFields, f)
				}
			} else {
				dbFields = append(dbFields, f)
			}
		}
	}

	// A read with no field list selects the registered database columns. The
	// registry never registers id (it is implicit), so the SELECT used to omit
	// the primary key. The record then had no record["id"], the batch x2many
	// loaders -- which group children by the parent id -- ran with an empty id
	// list and returned no children, and the assignment step below could not
	// match them to a record either. Every one2many/many2many therefore read
	// as empty whenever the caller passed no field list, which is exactly the
	// shape of the report engine's read. Select id explicitly, as Odoo's read
	// always returns it.
	if modelDefFound && len(fields) == 0 {
		hasID := false
		for _, f := range dbFields {
			if f == "id" {
				hasID = true
				break
			}
		}
		if !hasID {
			dbFields = append([]string{"id"}, dbFields...)
		}
	}

	// Configure SELECT columns
	if len(fields) == 0 && len(dbFields) == 0 && !modelDefFound {
		// Fallback to * if we can't determine fields from registry
		builder.Select("*")
	} else if len(fields) == 0 && len(dbFields) > 0 {
		quotedFields := make([]string, len(dbFields))
		for i, f := range dbFields {
			colName := f
			if modelDefFound {
				if field, ok := modelDef.Fields()[f]; ok && field.Type() == "many2one" {
					colName = many2oneColumnName(f)
				}
			}
			quotedFields[i] = fmt.Sprintf(`"%s"`, colName)
		}
		builder.Select(quotedFields...)
	} else {
		// When specific fields are requested, select * to read table columns
		// and avoid column missing errors for custom model definitions.
		builder.Select("*")
	}

	// Add WHERE clause for IDs. When a company scope is active, restrict the
	// fetch to records owned by the current environment company so that a direct
	// read returns exactly the set a scoped search would surface for these ids.
	// A long id list is bound as a single array parameter. Binding one
	// placeholder per id hits the driver's 65535-parameter ceiling, and this is
	// reachable in normal use: a JSON-RPC search_read without a `limit` kwarg
	// runs an unbounded Search and hands every matching id straight to Read, so
	// the failure would appear only once a table outgrew the ceiling.
	var (
		args        []interface{}
		idCondition string
	)
	if len(ids) > inlineIDListLimit {
		idList := make([]int64, len(ids))
		copy(idList, ids)
		args = append(args, idList)
		idCondition = "id = ANY($1)"
	} else {
		placeholders := make([]string, len(ids))
		args = make([]interface{}, len(ids))
		for i, id := range ids {
			placeholders[i] = fmt.Sprintf("$%d", i+1)
			args[i] = id
		}
		idCondition = fmt.Sprintf("id IN (%s)", strings.Join(placeholders, ", "))
	}
	if len(companyScopeIDs) == 1 {
		// A record with no company is shared, as in most of the reference's
		// multi-company rules; sale.order's omits it and this follows
		// company.CompanyScopeAdmitsShared.
		if company.OrganisationScopeAdmitsShared(model) {
			idCondition += fmt.Sprintf(" AND (\"company_id\" IS NULL OR \"company_id\" = $%d)", len(args)+1)
		} else {
			idCondition += fmt.Sprintf(" AND \"company_id\" = $%d", len(args)+1)
		}
		args = append(args, companyScopeIDs[0])
	} else if len(companyScopeIDs) > 1 {
		if company.OrganisationScopeAdmitsShared(model) {
			idCondition += fmt.Sprintf(" AND (\"company_id\" IS NULL OR \"company_id\" = ANY($%d))", len(args)+1)
		} else {
			idCondition += fmt.Sprintf(" AND \"company_id\" = ANY($%d)", len(args)+1)
		}
		args = append(args, companyScopeIDs)
	}
	builder.Where(idCondition, args...)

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
			// A many2many field declared array-stored (ir.ui.menu.groups_id) is
			// a PostgreSQL array column, not a junction: scan it directly.
			if modelDefFound {
				if field, ok := modelDef.Fields()[col]; ok && field.Type() == "many2many" && field.ArrayStored() {
					var arr []int64
					valuePtrs[i] = &arr
					values[i] = &arr
					continue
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
			if modelDefFound && col != "id" && (strings.HasSuffix(col, "_id") || auditUIDFields[col]) {
				potentialFieldName := fieldNameForColumn(col)
				if field, ok := modelDef.Fields()[potentialFieldName]; ok && field.Type() == "many2one" {
					fieldName = potentialFieldName
				}
			}
			// Handle array pointers (for PostgreSQL arrays)
			if arrPtr, ok := val.(*[]int64); ok && arrPtr != nil {
				// A NULL array column is an empty many2many in the reference,
				// which reads it as [] rather than false/null.
				ids := *arrPtr
				if ids == nil {
					ids = []int64{}
				}
				record[fieldName] = ids
				continue
			}
			// NUMERIC columns must surface as JSON numbers, not decimal strings.
			if num, ok := numericJSONValue(val); ok {
				record[fieldName] = num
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

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	// Resolve company-dependent JSONB columns into the current company's scalar
	// value before relational and computed fields are layered on top.
	resolveCompanyDependentReads(ctx, modelDef, results)

	// PHASE 2: Batch load relational fields (N+1 optimization)
	if modelDefFound && len(results) > 0 {
		// Array-stored many2many fields are already loaded from their column.
		var actualM2MFields []string
		for _, f := range many2manyFields {
			field := modelDef.Fields()[f]
			if field != nil && field.ArrayStored() {
				continue
			}
			actualM2MFields = append(actualM2MFields, f)
		}

		// Batch load one2many fields
		if len(one2manyFields) > 0 {
			one2manyData, err := batchLoadOne2manyFields(ctx, dbPool, reg, model, recordIDs, one2manyFields)
			if err != nil {
				return nil, fmt.Errorf("failed to load one2many fields: %w", err)
			}
			// Assign to records
			for i, record := range results {
				recordID := extractRecordID(record["id"])
				if recordID > 0 {
					for fieldName, fieldData := range one2manyData {
						// An empty x2many reads as [] in the reference; it
						// used to be left out of the record entirely.
						if relatedRecords := fieldData[recordID]; len(relatedRecords) > 0 {
							results[i][fieldName] = relatedRecords
						} else {
							results[i][fieldName] = []map[string]interface{}{}
						}
					}
				}
			}
		}

		// Batch load many2many fields (including res.users.groups_id)
		if len(actualM2MFields) > 0 {
			many2manyData, err := batchLoadMany2manyFields(ctx, dbPool, reg, model, recordIDs, actualM2MFields)
			if err != nil {
				return nil, fmt.Errorf("failed to load many2many fields: %w", err)
			}
			// Assign to records
			for i, record := range results {
				recordID := extractRecordID(record["id"])
				if recordID > 0 {
					for fieldName, fieldData := range many2manyData {
						if relatedIDs := fieldData[recordID]; len(relatedIDs) > 0 {
							results[i][fieldName] = relatedIDs
						} else {
							results[i][fieldName] = []int64{}
						}
					}
				}
			}
		}
	}

	// PHASE 3: Compute non-stored computed fields
	if modelDefFound && len(results) > 0 && len(computedFields) > 0 {
		methodRegistry := computed.GetMethodRegistry()

		// Resolve read-wide preparation once per field before the per-record
		// loop. A field whose backing data is list-shaped (res.partner's
		// parent-chain display_name prefix, for example) can then run one
		// query for the whole read instead of one per record; the context it
		// returns carries the batched result the compute function looks up.
		preparedCtx := make(map[string]context.Context, len(computedFields))
		for _, fieldName := range computedFields {
			field, ok := modelDef.Fields()[fieldName]
			if !ok || field.Compute() == "" || field.Store() {
				continue
			}
			if _, ok := methodRegistry.Get(model, fieldName); !ok {
				continue
			}
			preparedCtx[fieldName] = ctx
			if prepare, ok := methodRegistry.GetPrepare(model, fieldName); ok {
				if fieldCtx, err := prepare(ctx, results); err == nil && fieldCtx != nil {
					preparedCtx[fieldName] = fieldCtx
				}
			}
		}

		for i, record := range results {
			recordID := extractRecordID(record["id"])
			if recordID == 0 {
				continue
			}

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
					if value, err := computeFunc(preparedCtx[fieldName], recordID, record); err == nil {
						results[i][fieldName] = value
					}
				}
			}
		}
	}

	// Translate translatable fields
	if modelDefFound && len(results) > 0 {
		lang := "en_US"
		envObj, hasEnv := env.FromContext(ctx)
		if hasEnv {
			lang = envObj.Lang()
		}

		// Collect translatable fields
		translatableFields := make(map[string]bool)
		for fieldName, field := range modelDef.Fields() {
			if field.Translate() {
				if accessibleSet == nil || accessibleSet[fieldName] {
					translatableFields[fieldName] = true
				}
			}
		}

		if len(translatableFields) > 0 && lang != "en_US" {
			_ = translation.TranslateFields(ctx, dbPool, model, results, lang)
		}
	}

	// PHASE 4: Fill delegated (_inherits) fields from parent records.
	if modelDefFound && len(delegatedFields) > 0 {
		if err := proxyDelegatedReads(ctx, dbPool, reg, modelDef, results, delegatedFields); err != nil {
			return nil, err
		}
	}

	// A credential never leaves the ORM: it reads as "" like the reference.
	maskCredentialFields(model, results)

	// PHASE 5: Post-filtering based on field access permissions
	if accessibleSet != nil {
		for _, record := range results {
			for k := range record {
				if !accessibleSet[k] {
					delete(record, k)
				}
			}
		}
	}

	// PHASE 6: Project down to the requested fields. Rows are fetched with
	// SELECT * so a custom model definition cannot break on a missing column,
	// but the caller asked for a specific field list and Odoo answers with
	// exactly that list plus id. Without this step every read -- REST
	// search_read, REST GET /:model/:id and JSON-RPC read alike -- returned the
	// whole record regardless of what was requested.
	if len(fields) > 0 {
		projectToRequestedFields(results, fields)
	}

	// PHASE 7: Restore the caller's id order. The rows are fetched with
	// `id IN (...)`, which carries no ordering, so PostgreSQL returns them in
	// whatever order it finds them -- in practice id order. Search resolves and
	// orders the ids, then hands them here, so without this step a search_read
	// silently discards the requested ordering and answers in insertion order.
	sortRecordsByIDOrder(results, ids)

	return results, nil
}

// projectToRequestedFields keeps only the fields the caller asked for, plus id,
// which Odoo always returns. Fields that were requested but never materialized
// (an unknown name, or one removed by field-level access filtering) are simply
// absent rather than present-and-empty, matching the reference.
func projectToRequestedFields(records []map[string]interface{}, fields []string) {
	keep := make(map[string]bool, len(fields)+1)
	keep["id"] = true
	for _, field := range fields {
		keep[field] = true
	}

	for _, record := range records {
		for key := range record {
			if !keep[key] {
				delete(record, key)
			}
		}
	}
}

// sortRecordsByIDOrder reorders records in place to match the sequence of ids
// the caller asked for. Records whose id is missing or unrecognized keep their
// relative position at the end, so a partial read degrades rather than drops
// rows.
func sortRecordsByIDOrder(records []map[string]interface{}, ids []int64) {
	if len(records) < 2 || len(ids) == 0 {
		return
	}

	position := make(map[int64]int, len(ids))
	for index, id := range ids {
		if _, seen := position[id]; !seen {
			position[id] = index
		}
	}

	// The rank travels with its record. Keying it by slice index would break as
	// soon as the sort swaps two elements, because the index no longer refers to
	// the record whose rank was recorded.
	type ranked struct {
		rank   int
		record map[string]interface{}
	}

	ordered := make([]ranked, len(records))
	for index, record := range records {
		entry := ranked{rank: len(ids) + index, record: record}
		if id, ok := recordID(record); ok {
			if p, known := position[id]; known {
				entry.rank = p
			}
		}
		ordered[index] = entry
	}

	sort.SliceStable(ordered, func(left, right int) bool {
		return ordered[left].rank < ordered[right].rank
	})

	for index, entry := range ordered {
		records[index] = entry.record
	}
}

// recordID extracts a record's id across the integer types a database driver
// may produce for it.
func recordID(record map[string]interface{}) (int64, bool) {
	switch value := record["id"].(type) {
	case int64:
		return value, true
	case int32:
		return int64(value), true
	case int:
		return int64(value), true
	case float64:
		return int64(value), true
	}
	return 0, false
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
	inverseFieldName := inverseFieldNameFor(field, fieldName, inferInverseFieldNameForRead)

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
			// NUMERIC columns must surface as JSON numbers, not decimal strings.
			if num, ok := numericJSONValue(val); ok {
				record[col] = num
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

		maskCredentialColumns(table, record)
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

	if field.ArrayStored() {
		// An array-stored many2many has no junction table: the ids arrive in
		// the record's own column and the read scan already put them there.
		return []int64{}, nil
	}

	j, ok := junctionFor(field)
	if !ok {
		return nil, fmt.Errorf("many2many field %s has no declared junction table", fieldName)
	}
	loaded, err := j.load(ctx, dbPool, []int64{recordID})
	if err != nil {
		return nil, err
	}
	return loaded[recordID], nil
}

// buildInClause builds an IN clause with numbered placeholders starting at startIdx
// Returns the clause "(val IN ($1, $2, ...))" and args slice
func buildInClause(ids []int64, startIdx int) (string, []interface{}) {
	if len(ids) == 0 {
		return "", nil
	}
	// Relational loading runs one of these per x2many field over the ids being
	// read, so the list is as large as the read itself. Past the inline limit
	// the ids go in as a single array parameter; every caller embeds the result
	// as `IN (%s)`, and `IN (SELECT unnest($1::bigint[]))` keeps that shape
	// valid without changing them.
	if len(ids) > inlineIDListLimit {
		idList := make([]int64, len(ids))
		copy(idList, ids)
		return fmt.Sprintf("SELECT unnest($%d::bigint[])", startIdx), []interface{}{idList}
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
		inverseFieldName := inverseFieldNameFor(field, fieldName, inferInverseFieldNameForRead)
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
			// A read that cannot load a requested relation must not answer as
			// though the relation were empty: surface the failure the way the
			// surrounding read path reports its other SQL errors.
			return nil, fmt.Errorf("failed to load one2many field %s: %w", fieldName, err)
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
				return nil, fmt.Errorf("failed to scan one2many field %s: %w", fieldName, err)
			}

			// Convert to map
			record := make(map[string]interface{})
			var parentID int64
			for i, col := range columns {
				val := values[i]
				// NUMERIC columns must surface as JSON numbers, not decimal strings.
				if num, ok := numericJSONValue(val); ok {
					record[col] = num
					if col == inverseFieldName {
						parentID = extractRecordID(num)
					}
					continue
				}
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

			maskCredentialColumns(table, record)
			if parentID > 0 {
				fieldResults[parentID] = append(fieldResults[parentID], record)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("failed to iterate one2many field %s: %w", fieldName, err)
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

		// An array-stored many2many (ir.ui.menu.groups_id) is read from its own
		// column, not a junction table.
		if field.ArrayStored() {
			continue
		}

		// Get relation model
		relationModel := field.Relation()
		if relationModel == "" {
			continue
		}

		// A declared junction is read exactly; res.users.groups_id, which used
		// to be special-cased here, declares res_groups_users_rel(uid, gid).
		j, ok := junctionFor(field)
		if !ok {
			return nil, fmt.Errorf("many2many field %s has no declared junction table", fieldName)
		}
		loaded, err := j.load(ctx, dbPool, recordIDs)
		if err != nil {
			return nil, err
		}
		result[fieldName] = loaded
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
	// A credential can be neither a group key, an aggregate, a sort key nor a
	// filter; a leaf on one matches everything, as in the reference.
	if err := checkCredentialGrouping(model, groupBy, aggregates); err != nil {
		return nil, 0, err
	}
	if err := checkCredentialOrder(model, orderBy); err != nil {
		return nil, 0, err
	}
	// Keep the caller's domain before record rules and company scope rewrite
	// it: Odoo's read_group reports the caller's domain in the "__domain" key
	// of every result row, not the effective WHERE clause.
	callerDomain := domainSlice(domain)
	// The credential leaf is neutralized after the caller's domain is kept, so
	// "__domain" still reports what the caller sent.
	if d, ok := domain.(dom.Domain); ok {
		domain = neutralizeCredentialLeaves(model, d)
	} else if d, ok := domain.([]interface{}); ok {
		domain = []interface{}(neutralizeCredentialLeaves(model, dom.Domain(d)))
	}

	// Grouped reads must enforce the same record rules and company scope as
	// search/read; otherwise dashboards can disclose restricted aggregates.
	if securityService, ok := security.FromContext(ctx); ok && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		if d, ok := domain.(dom.Domain); ok {
			modified, err := securityService.ApplyRecordRules(ctx, model, d, userID)
			if err != nil {
				return nil, 0, fmt.Errorf("failed to apply record rules: %w", err)
			}
			domain = modified
		} else if d, ok := domain.([]interface{}); ok {
			modified, err := securityService.ApplyRecordRules(ctx, model, dom.Domain(d), userID)
			if err != nil {
				return nil, 0, fmt.Errorf("failed to apply record rules: %w", err)
			}
			domain = modified
		}
	}
	// A record rule may address a function-search field (message_partner_ids) or
	// a dotted path into one; resolve those leaves before the parser compiles the
	// grouped WHERE clause, as search/count/exists do.
	if d, ok := domain.(dom.Domain); ok {
		resolved, err := resolveRuleDomainFields(ctx, dbPool, model, d)
		if err != nil {
			return nil, 0, err
		}
		domain = resolved
	} else if d, ok := domain.([]interface{}); ok {
		resolved, err := resolveRuleDomainFields(ctx, dbPool, model, dom.Domain(d))
		if err != nil {
			return nil, 0, err
		}
		domain = []interface{}(resolved)
	}
	if envObj, ok := env.FromContext(ctx); ok && !isGlobalModel(model) && !parentScopeReplacesCompanyScope(model) {
		if d, ok := domain.(dom.Domain); ok {
			domain = company.AddOrganisationScopeDomainForModel(d, envObj.ReadScope(), model)
		} else if d, ok := domain.([]interface{}); ok {
			domain = company.AddOrganisationScopeDomainForModel(dom.Domain(d), envObj.ReadScope(), model)
		}
	}
	builder := query.NewBuilder(table)
	var groupWhere string
	var groupWhereArgs []interface{}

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
			where, args, err := dom.ParseWithFields(domDomain, table, fieldTypeResolver(model))
			if err != nil {
				return nil, 0, fmt.Errorf("failed to parse domain: %w", err)
			}
			if where != "" {
				groupWhere, groupWhereArgs = where, args
				builder.Where(where, args...)
			}
		}
	}
	// A parent-scoped model's groups and totals cover only the rows whose
	// parent document the caller may read.
	groupScope, groupScopeArgs, err := addParentScope(ctx, dbPool, model, table, groupWhere, groupWhereArgs)
	if err != nil {
		return nil, 0, err
	}
	if groupScope != "" {
		builder.Where(groupScope, groupScopeArgs...)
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

	// Add aggregates. Odoo keys an aggregate by the field it aggregates
	// ("amount_total"), not by the SQL alias ("sum_amount_total"), so clients
	// can read the value under the field name they requested.
	for field, agg := range aggregates {
		selectCols = append(selectCols, fmt.Sprintf(`%s(%s) AS "%s"`, agg, field, field))
	}

	// Odoo always reports how many records fall in a group. With a groupby the
	// count is keyed after the first grouping field ("state_count"); an
	// ungrouped read collapses to one row keyed "__count".
	countKey := groupCountKey(groupBy)
	selectCols = append(selectCols, fmt.Sprintf(`COUNT(*) AS "%s"`, countKey))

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
			field, direction, err := parseOrderPart(part)
			if err != nil {
				return nil, 0, err
			}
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
			where, args, err := dom.ParseWithFields(domDomain, table, fieldTypeResolver(model))
			if err == nil && where != "" {
				countBuilder.Where(where, args...)
			}
		}
	}
	if groupScope != "" {
		countBuilder.Where(groupScope, groupScopeArgs...)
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
		// An empty group key is False in Odoo, both in the row and in the
		// group's __domain -- never null.
		for _, field := range groupBy {
			if record[field] == nil {
				record[field] = false
			}
		}
		// Odoo hands back the domain that would fetch this group's records,
		// so a client can drill into the group without reconstructing the
		// groupby predicate itself.
		record["__domain"] = groupEnvelopeDomain(callerDomain, groupBy, record)
		results = append(results, record)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("error iterating rows: %w", err)
	}

	if err := labelMany2oneGroupKeys(ctx, dbPool, model, groupBy, results); err != nil {
		return nil, 0, err
	}

	return results, totalCount, nil
}

// labelMany2oneGroupKeys turns each many2one group key from a bare id into
// Odoo's (id, display_name) pair, e.g. partner_id: [3, "Administrator"].
// Checked against the pinned reference: its read_group answers the pair, and a
// grouped list needs the label for its group header rather than "1241". The
// __domain keeps the bare id, as the reference's does. Labels come from Read,
// so computed display_name values apply; a related record Read does not return
// (for example one hidden by a record rule) keeps an empty label -- the
// reference reads the label with sudo.
func labelMany2oneGroupKeys(ctx context.Context, dbPool *db.Pool, model string, groupBy []string, results []map[string]interface{}) error {
	reg := registry.GetRegistry()
	if reg == nil || len(results) == 0 {
		return nil
	}
	modelDef, ok := reg.Get(model)
	if !ok {
		return nil
	}
	for _, field := range groupBy {
		fieldDef, ok := modelDef.Fields()[field]
		if !ok || fieldDef.Type() != "many2one" || fieldDef.Relation() == "" {
			continue
		}
		relation, ok := reg.Get(fieldDef.Relation())
		if !ok {
			continue
		}
		var ids []int64
		for _, row := range results {
			if id, ok := groupKeyID(row[field]); ok {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			continue
		}
		related, err := Read(ctx, dbPool, reg, fieldDef.Relation(), relation.Table(), ids, LabelReadFields(relation))
		if err != nil {
			return fmt.Errorf("failed to label %s group keys: %w", field, err)
		}
		labels := make(map[int64]string, len(related))
		for _, rec := range related {
			id, ok := groupKeyID(rec["id"])
			if !ok {
				continue
			}
			if label, _ := rec["display_name"].(string); label != "" {
				labels[id] = label
			} else if label, _ := rec["name"].(string); label != "" {
				labels[id] = label
			}
		}
		for _, row := range results {
			if id, ok := groupKeyID(row[field]); ok {
				row[field] = []interface{}{id, labels[id]}
			}
		}
	}
	return nil
}

// groupKeyID reads a scanned integer id; false (an empty group) is not an id.
func groupKeyID(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int32:
		return int64(v), true
	case int:
		return int64(v), true
	}
	return 0, false
}

// groupCountKey names the record count Odoo returns for a read_group row.
// Odoo groups only one level by default and keys the count after that first
// grouping field ("state_count"); an ungrouped read returns one row keyed
// "__count".
func groupCountKey(groupBy []string) string {
	if len(groupBy) > 0 {
		return groupBy[0] + "_count"
	}
	return "__count"
}

// domainSlice normalises the various domain representations an operation may
// receive into a dom.Domain without mutating the caller's value.
func domainSlice(domain interface{}) dom.Domain {
	switch d := domain.(type) {
	case dom.Domain:
		return append(dom.Domain{}, d...)
	case []interface{}:
		return append(dom.Domain{}, d...)
	default:
		return dom.Domain{}
	}
}

// groupEnvelopeDomain builds the "__domain" Odoo attaches to a read_group row:
// the caller's domain AND each grouping predicate. When the caller's domain is
// empty the result is just the grouping predicates; otherwise the two are
// combined with a single "&" prefix, matching Odoo's expression.AND result.
func groupEnvelopeDomain(base dom.Domain, groupBy []string, record map[string]interface{}) []interface{} {
	if len(groupBy) == 0 {
		return append([]interface{}{}, base...)
	}

	conditions := make([]interface{}, 0, len(groupBy))
	for _, field := range groupBy {
		conditions = append(conditions, []interface{}{field, "=", domainScalarValue(record[field])})
	}

	groupDomain := make([]interface{}, 0, len(conditions)*2)
	for i := 1; i < len(conditions); i++ {
		groupDomain = append(groupDomain, "&")
	}
	groupDomain = append(groupDomain, conditions...)

	if len(base) == 0 {
		return groupDomain
	}

	// Odoo's expression.AND normalizes each operand first, so a caller domain
	// of two implicitly-ANDed leaves [A, B] becomes ["&", A, B] before the
	// group predicate is added: ["&", "&", A, B, G]. Without the normalization
	// the result was ["&", A, B, G] -- equivalent, but not the reference's value.
	terms := topLevelDomainTerms(base)
	combined := make([]interface{}, 0, terms+len(base)+len(groupDomain))
	for i := 0; i < terms; i++ {
		combined = append(combined, "&")
	}
	combined = append(combined, base...)
	combined = append(combined, groupDomain...)
	return combined
}

// topLevelDomainTerms counts the top-level expressions in a prefix-notation
// domain: "&" and "|" take two operands, "!" takes one, anything else is a
// leaf. [A, B] has two terms; ["&", A, B] has one.
func topLevelDomainTerms(domain dom.Domain) int {
	terms, need := 0, 0
	for _, token := range domain {
		if need == 0 {
			terms++
			need = 1
		}
		switch token {
		case "&", "|":
			need++
		case "!":
		default:
			need--
		}
	}
	return terms
}

// domainScalarValue renders a scanned column value so it survives a JSON round
// trip inside "__domain". Byte slices become strings and NUMERIC values become
// float64, mirroring how Read serialises the same columns.
func domainScalarValue(value interface{}) interface{} {
	if raw, ok := value.([]byte); ok {
		return string(raw)
	}
	if numeric, ok := numericJSONValue(value); ok {
		return numeric
	}
	return value
}
