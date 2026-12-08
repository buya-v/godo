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
	"github.com/buya-v/godo/internal/security"

	"github.com/rs/zerolog/log"
)

// Create creates a new record
func Create(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, constraintValidator *constraint.Validator, model string, table string, values map[string]interface{}) (int64, error) {
	// Reject values outside a selection field's declared options, as Odoo does.
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			if err := validateSelectionValues(modelDef, model, values); err != nil {
				return 0, err
			}
		}
	}

	// Check create permission
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		hasAccess, err := securityService.CheckAccess(ctx, model, security.PermCreate, userID)
		if err != nil {
			return 0, fmt.Errorf("failed to check access: %w", err)
		}
		if !hasAccess {
			return 0, accessDenied("no create permission on model %s", model)
		}
	}

	// Fill values the model derives from other records (for example a sale
	// order line's name from its product). The reference computes these on
	// create, so a column that is NOT NULL there has a value by INSERT time.
	// It runs after the create-permission check -- a caller who may not create
	// the record must not trigger lookups on its behalf -- and before
	// constraint validation, which has to see the derived values.
	if err := applyCreateDefaults(ctx, dbPool, reg, model, values); err != nil {
		return 0, err
	}

	// An ir.attachment derives its stored type, mimetype, byte size and
	// checksum from the base64 `datas` content, as the reference does.
	if model == "ir.attachment" {
		if err := normalizeAttachmentValues(values); err != nil {
			return 0, err
		}
	}

	// A credential is stored hashed whichever API created the record.
	if err := hashCredentialValues(model, values, false); err != nil {
		return 0, err
	}

	// Validate constraints before creating
	if constraintValidator != nil {
		if err := constraintValidator.Validate(ctx, model, values); err != nil {
			return 0, constraintViolation(err)
		}
	}

	// Check field-level create permissions
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		var restrictedFields []string
		for fieldName := range values {
			// Skip system fields
			if fieldName == "id" {
				continue
			}

			hasFieldAccess, err := securityService.CheckFieldAccess(ctx, model, fieldName, security.PermCreate, userID)
			if err != nil {
				return 0, fmt.Errorf("failed to check field access for %s: %w", fieldName, err)
			}
			if !hasFieldAccess {
				restrictedFields = append(restrictedFields, fieldName)
			}
		}
		// Return error if user tried to create with restricted fields
		if len(restrictedFields) > 0 {
			return 0, accessDenied("no create permission on field(s): %s", strings.Join(restrictedFields, ", "))
		}
	}

	// Odoo company-aware records may only be created in a company available in
	// the caller's explicit membership set. This mirrors the Write guard so
	// REST, JSON-RPC, imports, and custom methods share the same invariant.
	if hasSecurity && !security.IsSuperuser(ctx) {
		if rawCompany, ok := values["company_id"]; ok && rawCompany != nil {
			companyID, ok := coerceInt64(rawCompany)
			if !ok || companyID <= 0 {
				return 0, fmt.Errorf("invalid company_id value")
			}
			userID, _ := security.GetUserID(ctx)
			allowed, err := securityService.CanAccessOrganisation(ctx, userID, companyID)
			if err != nil {
				return 0, fmt.Errorf("failed to check company access: %w", err)
			}
			if !allowed {
				return 0, accessDenied("company %d is not allowed for user", companyID)
			}
		}
	}

	// Route delegated (_inherits) field values to the parent record: create or
	// update the parent and link it through the delegate many2one field.
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok && len(modelDef.Inherits()) > 0 {
			delegatedValues, localValues := splitDelegatedValues(modelDef, values)
			if err := createDelegatedParents(ctx, dbPool, reg, recomputeMgr, constraintValidator, modelDef, delegatedValues, localValues); err != nil {
				return 0, err
			}
			values = localValues
		}
	}

	// Add timestamps. They carry the same registry gate as create_uid and
	// write_uid below: the model has to declare the field, because a table that
	// does not carry the columns must not have them forced into its INSERT.
	now := time.Now().UTC() // timestamp columns hold UTC, as in the reference
	setCreateDate, setWriteDate := auditTimestampColumns(reg, model)
	if setCreateDate {
		values["create_date"] = now
	}
	if setWriteDate {
		values["write_date"] = now
	}

	// Record authorship alongside the timestamps, as Odoo does. Two things gate
	// it: the model has to declare the fields (a table that does not carry the
	// columns must not have them forced into its INSERT), and the context has to
	// name a user -- bootstrap, migrations and system jobs leave them NULL rather
	// than attributing the write to someone who did not make it.
	if uid, ok := security.GetUserID(ctx); ok && uid > 0 && reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			if _, declared := modelDef.Fields()["create_uid"]; declared {
				values["create_uid"] = uid
			}
			if _, declared := modelDef.Fields()["write_uid"]; declared {
				values["write_uid"] = uid
			}
		}
	}

	// Auto-assign company_id if model has company_id field and it's not set
	if envObj, hasEnv := env.FromContext(ctx); hasEnv && envObj.Organisation() > 0 {
		if _, exists := values["company_id"]; !exists {
			// Check if model has company_id field
			if reg != nil {
				if modelDef, ok := reg.Get(model); ok {
					if _, hasCompanyField := modelDef.Fields()["company_id"]; hasCompanyField {
						values["company_id"] = envObj.Organisation()
					}
				}
			}
		}
	}

	// Enforce the same company-consistency invariant as Write: a company-aware
	// many2one target must belong to the same company as the new record.
	if hasSecurity && !security.IsSuperuser(ctx) && reg != nil {
		if err := validateRelationalCompanyConsistency(ctx, dbPool, reg, model, values); err != nil {
			return 0, err
		}
	}

	// Handle one2many fields (extract and process separately)
	// Note: one2many fields need parent ID, so we'll process them after creation
	one2manyValues := make(map[string]interface{})
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			for fieldName, value := range values {
				if field, ok := modelDef.Fields()[fieldName]; ok && field.Type() == "one2many" {
					one2manyValues[fieldName] = value
					delete(values, fieldName) // Remove from regular values
				}
			}
		}
	}

	// Handle many2many fields (extract and process separately)
	// Note: many2many fields need parent ID, so we'll process them after creation
	many2manyValues := make(map[string]interface{})
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			for fieldName, value := range values {
				if field, ok := modelDef.Fields()[fieldName]; ok && field.Type() == "many2many" {
					many2manyValues[fieldName] = value
					delete(values, fieldName) // Remove from regular values
				}
			}
		}
	}

	// Convert company-dependent scalar values into their per-company JSONB map.
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			companyID := int64(0)
			if envObj, hasEnv := env.FromContext(ctx); hasEnv {
				companyID = envObj.Organisation()
			}
			for fieldName, value := range values {
				if field, ok := modelDef.Fields()[fieldName]; ok && field.OrganisationDependent() {
					patch, err := encodeCompanyDependentPatch(companyID, value)
					if err != nil {
						return 0, fmt.Errorf("company-dependent field %s: %w", fieldName, err)
					}
					values[fieldName] = patch
				}
			}
		}
	}

	// Convert many2one field names to column names (add _id suffix if not already present)
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			convertedValues := make(map[string]interface{})
			for fieldName, value := range values {
				colName := fieldName
				if field, ok := modelDef.Fields()[fieldName]; ok && field.Type() == "many2one" {
					colName = many2oneColumnName(fieldName)
				}
				convertedValues[colName] = value
			}
			values = convertedValues
		}
	}

	// Build the INSERT. A model can be left with no column-backed value at
	// all: stock.backorder.confirmation declares only pick_ids, a many2many
	// stored in its junction table and handled after this statement, and the
	// registry gate above drops its audit columns. A column-less INSERT is a
	// SQL syntax error, so create the row from the table's own defaults
	// instead -- the id comes from its sequence and the audit columns from
	// their DEFAULT CURRENT_TIMESTAMP. This mirrors the empty-SET guard in
	// write.go; the statement still returns the new id so the many2many and
	// one2many handlers below can write the relation rows.
	var sql string
	var args []interface{}
	if len(values) == 0 {
		sql = fmt.Sprintf("INSERT INTO %s DEFAULT VALUES", table)
	} else {
		builder := query.NewBuilder(table)
		sql, args = builder.BuildInsert(values)
	}

	// Execute query and get the new ID
	var id int64
	err := dbPool.QueryRow(ctx, sql+" RETURNING id", args...).Scan(&id)
	if err != nil {
		if reg != nil {
			if modelDef, ok := reg.Get(model); ok {
				if classified := requiredFieldViolation(err, model, modelDef); classified != nil {
					return 0, classified
				}
			}
		}
		return 0, fmt.Errorf("failed to create record: %w", err)
	}

	// The reference checks a newly created record against the caller's record
	// rules and raises AccessError when it falls outside them -- a salesman may
	// not create a lead or order assigned to another salesman. This runs after
	// the INSERT on the same (caller-bound) transaction, so a refused create
	// rolls back with it instead of leaving the row behind (SEC-002d). The
	// existence and rule-evaluation queries are skipped for a model with no
	// applicable rule.
	if err := RequireRecordRules(ctx, dbPool, model, table, []int64{id}); err != nil {
		return 0, err
	}
	// A new message, follower, activity or attachment must hang off a
	// document the caller may write; checked on the inserted row, in the same
	// transaction, so a refusal rolls the row back.
	if err := RequireParentAccess(ctx, dbPool, model, table, []int64{id}, ParentWrite); err != nil {
		return 0, err
	}

	// Process one2many fields after parent record is created
	if len(one2manyValues) > 0 {
		// A one2many command that cannot be applied is an error, as in the
		// reference. It used to be logged and the create reported success with
		// the commands silently dropped.
		if _, err := HandleOne2manyFields(ctx, dbPool, reg, recomputeMgr, constraintValidator, model, id, one2manyValues); err != nil {
			return 0, err
		}
	}

	// Process many2many fields after parent record is created
	if len(many2manyValues) > 0 {
		// A link that cannot be stored is an error, as in the reference. It
		// used to be logged and the create reported success with the links
		// silently dropped.
		if _, err := HandleMany2manyFields(ctx, dbPool, reg, model, id, many2manyValues); err != nil {
			return 0, err
		}
	}

	// Compute stored computed fields after creation
	if reg != nil && recomputeMgr != nil {
		if modelDef, ok := reg.Get(model); ok {
			for fieldName, field := range modelDef.Fields() {
				if field.Compute() != "" && field.Store() {
					// A writable computed field the caller gave a value for
					// keeps that value, as in the reference, where the value
					// passed to create protects the field from its compute.
					// sale.order.validity_date is one: an explicit expiration
					// was replaced by today + the company's validity days.
					if _, given := values[fieldName]; given && !field.Readonly() {
						continue
					}
					recomputeMgr.MarkForRecompute(model, fieldName, []int64{id})
				}
			}
			if err := recomputeMgr.ProcessPending(ctx, model, table, 10); err != nil {
				log.Warn().Err(err).Str("model", model).Int64("id", id).Msg("Failed to process computed fields after create")
			}

			// Trigger recomputation on parent records (for many2one relationships)
			// This handles cases like creating order lines that should update order totals
			for fieldName, field := range modelDef.Fields() {
				if field.Type() == "many2one" && field.Relation() != "" {
					parentID := getParentIDFromColumn(values, fieldName)
					if parentID > 0 {
						if parentModel, ok := reg.Get(field.Relation()); ok {
							parentTable := strings.ReplaceAll(parentModel.Name(), ".", "_")
							for parentFieldName, parentField := range parentModel.Fields() {
								if parentField.Compute() != "" && parentField.Store() {
									recomputeMgr.MarkForRecompute(parentModel.Name(), parentFieldName, []int64{parentID})
								}
							}
							if err := recomputeMgr.ProcessPending(ctx, parentModel.Name(), parentTable, 10); err != nil {
								log.Warn().Err(err).Str("parent_model", parentModel.Name()).Int64("parent_id", parentID).Msg("Failed to recompute parent fields after create")
							}
						}
					}
				}
			}
		}
	}

	// Run the model's after-create hook last, in the same transaction as the
	// INSERT, so state that depends on the new record (for example a
	// mail.thread creator's follower row) is committed with it or rolls back
	// together.
	if err := applyCreatePost(ctx, dbPool, reg, model, []int64{id}); err != nil {
		return 0, err
	}

	invalidateCache(ctx, model, []int64{id})

	return id, nil
}

// auditTimestampColumns reports whether an INSERT of model should carry
// create_date and write_date. The registry is authoritative when it describes
// the model: a table that does not declare a column must not have it forced
// into its INSERT, the same gate create_uid and write_uid already use. When the
// registry cannot describe the model -- a nil registry, or a model it does not
// know -- the answer is not knowable, so the timestamps keep their previous
// unconditional behaviour, mirroring modelNeedsWriteDate (write.go) which
// defaults to true for the same reason.
func auditTimestampColumns(reg *registry.Registry, model string) (setCreateDate, setWriteDate bool) {
	setCreateDate, setWriteDate = true, true
	if reg == nil {
		return
	}
	modelDef, ok := reg.Get(model)
	if !ok {
		return
	}
	_, setCreateDate = modelDef.Fields()["create_date"]
	_, setWriteDate = modelDef.Fields()["write_date"]
	return
}

// getParentIDFromColumn extracts parent ID from values for a many2one field
// At this point values has column names (with _id suffix for many2one fields)
func getParentIDFromColumn(values map[string]interface{}, fieldName string) int64 {
	// Try field name with _id suffix (standard column name for many2one)
	colName := many2oneColumnName(fieldName)
	if val, ok := values[colName]; ok {
		return toInt64(val)
	}
	// Try field name directly as fallback
	if val, ok := values[fieldName]; ok {
		return toInt64(val)
	}
	return 0
}

// toInt64 converts various numeric types to int64
func toInt64(val interface{}) int64 {
	switch v := val.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case float64:
		return int64(v)
	case float32:
		return int64(v)
	}
	return 0
}

// CreateBatch creates multiple records using optimized batch INSERT
func CreateBatch(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, constraintValidator *constraint.Validator, model string, table string, records []map[string]interface{}) ([]int64, error) {
	if len(records) == 0 {
		return []int64{}, nil
	}

	// Add timestamps to all records, beneath the same registry gate as the
	// single-create path: a model that does not declare the columns must not
	// have them forced into the batch INSERT.
	now := time.Now().UTC() // timestamp columns hold UTC, as in the reference
	setCreateDate, setWriteDate := auditTimestampColumns(reg, model)
	for _, record := range records {
		if setCreateDate {
			record["create_date"] = now
		}
		if setWriteDate {
			record["write_date"] = now
		}
	}

	// Check if all records have the same fields (optimized path)
	if allSameFields(records) {
		ids, err := createBatchOptimized(ctx, dbPool, table, records)
		if err != nil {
			return nil, err
		}
		// A batch is subject to the same record-rule check as a single create:
		// the reference refuses (and the caller rolls back) a batch whose new
		// rows fall outside the caller's rules.
		if err := RequireRecordRules(ctx, dbPool, model, table, ids); err != nil {
			return nil, err
		}
		if err := RequireParentAccess(ctx, dbPool, model, table, ids, ParentWrite); err != nil {
			return nil, err
		}
		if err := applyCreatePost(ctx, dbPool, reg, model, ids); err != nil {
			return nil, err
		}
		invalidateCache(ctx, model, ids)
		return ids, nil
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

	invalidateCache(ctx, model, ids)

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

	// Every record can be column-less when the model declares no scalar
	// field at all (only x2many relations, applied after the row exists) and
	// the audit gate above dropped the timestamps. A column-less batch INSERT
	// is a SQL syntax error, so create each row from the table's defaults and
	// collect its sequence id, mirroring the single-create guard and the
	// empty-SET guard in write.go.
	if len(fields) == 0 {
		ids := make([]int64, 0, len(records))
		for range records {
			var id int64
			if err := dbPool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s DEFAULT VALUES RETURNING id", table)).Scan(&id); err != nil {
				return nil, fmt.Errorf("failed to create record: %w", err)
			}
			ids = append(ids, id)
		}
		return ids, nil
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

	modelDef, ok := reg.Get(model)
	if !ok {
		return fmt.Errorf("model %s not found", model)
	}

	// Check required fields
	for fieldName, field := range modelDef.Fields() {
		// Skip computed fields (they're computed, not provided)
		if field.Compute() != "" {
			continue
		}

		// Skip readonly fields (they shouldn't be in create request)
		if field.Readonly() {
			continue
		}

		// Check if required field is missing
		if field.Required() {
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
