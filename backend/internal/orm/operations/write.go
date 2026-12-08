package operations

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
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

// writeDateColumnCache caches whether a table physically carries the
// write_date column, so the schema check runs at most once per table.
var writeDateColumnCache sync.Map // table name -> bool

// modelNeedsWriteDate reports whether an UPDATE of model should set
// write_date. It is true when the registry does not describe the model or the
// model declares the field. Otherwise the physical table is consulted: some
// callers pass a partial registry for a table that does carry the column
// (res_partner), while mail.notification genuinely has none.
func modelNeedsWriteDate(ctx context.Context, pool *db.Pool, reg *registry.Registry, model string) bool {
	if reg == nil {
		return true
	}
	modelDef, ok := reg.Get(model)
	if !ok {
		return true
	}
	if _, declared := modelDef.Fields()["write_date"]; declared {
		return true
	}
	table := modelDef.Table()
	if table == "" {
		return true
	}
	if cached, ok := writeDateColumnCache.Load(table); ok {
		return cached.(bool)
	}
	var exists bool
	if err := pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM information_schema.columns
		  WHERE table_schema = 'public' AND table_name = $1 AND column_name = 'write_date')`,
		table).Scan(&exists); err != nil {
		return true
	}
	writeDateColumnCache.Store(table, exists)
	return exists
}

// Write updates records
func Write(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, constraintValidator *constraint.Validator, model string, table string, ids []int64, values map[string]interface{}) error {
	if len(ids) == 0 {
		return nil
	}

	// Check bulk operation limit
	if err := CheckBulkLimit(len(ids)); err != nil {
		return err
	}

	// Reject values outside a selection field's declared options, as Odoo does.
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			if err := validateSelectionValues(modelDef, model, values); err != nil {
				return err
			}
		}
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
			return accessDenied("no write permission on model %s", model)
		}
	}

	// A record rule that hides a record from the caller also forbids writing it,
	// even when the caller knows the id; the reference raises AccessError
	// (SEC-002c).
	if err := RequireRecordRules(ctx, dbPool, model, table, ids); err != nil {
		return err
	}
	// Changing a message, follower, activity or attachment needs a writable
	// parent document.
	if err := RequireParentAccess(ctx, dbPool, model, table, ids, ParentWrite); err != nil {
		return err
	}

	// Rewriting an ir.attachment's content re-derives its type, mimetype, byte
	// size and checksum, as the reference does and as create does.
	if model == "ir.attachment" {
		if err := normalizeAttachmentValues(values); err != nil {
			return err
		}
	}

	// A credential is stored hashed whichever API wrote it.
	if err := hashCredentialValues(model, values, true); err != nil {
		return err
	}
	if hasSecurity && !security.IsSuperuser(ctx) && reg != nil {
		if err := validateRelationalCompanyConsistency(ctx, dbPool, reg, model, values); err != nil {
			return err
		}
	}

	// Odoo company-aware records may only be assigned to a company available
	// in the caller's explicit membership set. Enforce this at the ORM write
	// boundary so REST, JSON-RPC, imports, and custom methods share the rule.
	if hasSecurity && !security.IsSuperuser(ctx) {
		if rawCompany, ok := values["company_id"]; ok && rawCompany != nil {
			companyID, ok := coerceInt64(rawCompany)
			if !ok || companyID <= 0 {
				return fmt.Errorf("invalid company_id value")
			}
			userID, _ := security.GetUserID(ctx)
			allowed, err := securityService.CanAccessOrganisation(ctx, userID, companyID)
			if err != nil {
				return fmt.Errorf("failed to check company access: %w", err)
			}
			if !allowed {
				return accessDenied("company %d is not allowed for user", companyID)
			}
		}
	}

	// Odoo raises MissingError when a write targets ids that no longer exist.
	// The UPDATE below reports success when it matches no rows, so without this
	// check a caller writing to a deleted record is told the write worked and
	// only finds out when a subsequent read fails.
	if err := checkRecordsExist(ctx, dbPool, model, table, ids); err != nil {
		return err
	}

	// A model's own write override may refuse the values on records in their
	// current state before super().write() runs (sale.order.line refuses
	// protected fields when its order is locked).
	if err := applyWriteGuard(ctx, dbPool, reg, model, ids, values); err != nil {
		return err
	}

	// A caller who already knows a record id must not mutate a company-scoped
	// record that currently belongs to a company outside their membership set,
	// even when company_id itself is left untouched. Shared records (NULL/0
	// company) and models without a company_id field stay editable.
	if err := validateTargetRecordsCompanyMembership(ctx, dbPool, reg, model, ids); err != nil {
		return err
	}

	// When the write keeps a record in its current company (company_id absent), a
	// company-aware many2one value must still point at a target that belongs to a
	// company in the caller's membership set and matches the updated record's
	// current company. Without this, a caller who already knows an out-of-scope id
	// could link an own-company record to another company's partner while leaving
	// the record itself in place.
	if hasSecurity && !security.IsSuperuser(ctx) && reg != nil {
		if err := validateMany2oneWriteCompanyIsolation(ctx, dbPool, reg, model, ids, values); err != nil {
			return err
		}
	}

	// Validate constraints before writing
	// Exclude current record IDs from unique constraint checks
	if constraintValidator != nil {
		// For updates, exclude all IDs being updated from unique constraint checks
		// We'll check each ID separately to provide better error messages
		for _, id := range ids {
			if err := constraintValidator.ValidateWithExclude(ctx, model, values, &id); err != nil {
				return constraintViolation(err)
			}
		}
	}

	// Check field-level write permissions
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		var restrictedFields []string
		for fieldName := range values {
			// Skip system fields
			if isAuditField(fieldName) {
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
			return accessDenied("no write permission on field(s): %s", strings.Join(restrictedFields, ", "))
		}
	}

	// Get language from environment
	lang := "en_US"
	envObj, hasEnv := env.FromContext(ctx)
	if hasEnv {
		lang = envObj.Lang()
	}

	// Filter out readonly fields (like 'id', 'create_date') before processing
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

	// Route delegated (_inherits) field writes to the parent record.
	var delegatedValues map[string]map[string]interface{}
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok && len(modelDef.Inherits()) > 0 {
			delegatedValues, filteredValues = splitDelegatedValues(modelDef, filteredValues)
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
			// As with many2many: a command that cannot be applied -- a missing
			// target, a cascade the inverse forbids -- fails the write, as in
			// the reference. It used to be logged and the write reported
			// success with the commands silently dropped.
			if _, err := HandleOne2manyFields(ctx, dbPool, reg, recomputeMgr, constraintValidator, model, id, one2manyValues); err != nil {
				return err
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
			// As on create: a link that cannot be stored fails the write.
			if _, err := HandleMany2manyFields(ctx, dbPool, reg, model, id, many2manyValues); err != nil {
				return err
			}
		}
	}

	// Handle company-dependent fields: stored as a JSONB map keyed by company,
	// so the current company's scalar must be merged rather than overwriting the
	// whole column.
	companyDependentValues := make(map[string]interface{})
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			for fieldName, value := range regularValues {
				if field, ok := modelDef.Fields()[fieldName]; ok && field.OrganisationDependent() {
					companyDependentValues[fieldName] = value
					delete(regularValues, fieldName)
				}
			}
		}
	}

	// Add write_date timestamp. The reference maintains it only for models
	// with _log_access, and godo's mail.notification genuinely has no such
	// column (the reference sets _log_access = False), so it must not be
	// forced into that UPDATE. A model that declares the field, or one the
	// registry does not describe, keeps the legacy behaviour; a model that
	// does not declare it gets a cached schema check, so a partial registry
	// for a table that does carry the column (res_partner) still advances the
	// audit trail.
	if modelNeedsWriteDate(ctx, dbPool, reg, model) {
		regularValues["write_date"] = time.Now().UTC() // timestamp columns hold UTC
	}

	// ... and who made the write, when the model declares the field and the
	// context names a user.
	if uid, ok := security.GetUserID(ctx); ok && uid > 0 && reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			if _, declared := modelDef.Fields()["write_uid"]; declared {
				regularValues["write_uid"] = uid
			}
		}
	}

	// Convert many2one field names to column names (add _id suffix if not already present)
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			convertedValues := make(map[string]interface{})
			for fieldName, value := range regularValues {
				colName := fieldName
				if field, ok := modelDef.Fields()[fieldName]; ok && field.Type() == "many2one" {
					colName = many2oneColumnName(fieldName)
				}
				convertedValues[colName] = value
			}
			regularValues = convertedValues
		}
	}

	// A write that only touched relational or company-dependent fields (or a
	// model with no audit column) has nothing to put in the main UPDATE. An
	// empty SET is a SQL syntax error, so skip the statement and let the
	// handlers below apply the real changes.
	if len(regularValues) > 0 {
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
			if reg != nil {
				if modelDef, ok := reg.Get(model); ok {
					if classified := requiredFieldViolation(err, model, modelDef); classified != nil {
						return classified
					}
				}
			}
			return fmt.Errorf("failed to update records: %w", err)
		}
	}

	// A write that moves a message, follower, activity or attachment to
	// another document must land on one the caller may write. Checked after
	// the UPDATE on the caller's (transaction-bound) pool, like Create's
	// record-rule check, so a refusal rolls the move back.
	if valuesMoveParent(values) {
		if err := RequireParentAccess(ctx, dbPool, model, table, ids, ParentWrite); err != nil {
			return err
		}
	}

	// Merge company-dependent scalar values into their per-company JSONB columns.
	if len(companyDependentValues) > 0 {
		if err := writeCompanyDependentFields(ctx, dbPool, table, ids, companyDependentValues); err != nil {
			return err
		}
	}

	// Apply delegated (_inherits) field writes to the linked parent records.
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok && len(delegatedValues) > 0 {
			if err := proxyDelegatedWrites(ctx, dbPool, reg, recomputeMgr, constraintValidator, modelDef, table, ids, delegatedValues); err != nil {
				return err
			}
		}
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

	// Run the model's after-write hook in the same transaction as the UPDATE, so
	// state derived from the written values -- for example a company's commercial
	// fields propagated to its contacts -- commits or rolls back with it.
	if err := applyWritePost(ctx, dbPool, reg, model, ids, filteredValues); err != nil {
		return err
	}

	// Run the declared inverse for every explicitly written field. Odoo calls a
	// writable computed field's inverse when the field is set directly so the
	// value reaches whatever it is meant to persist; account.move.delivery_date
	// declares _inverse_delivery_date (a no-op) so an explicit value is kept
	// instead of being replaced by the next compute. An unregistered inverse is
	// skipped, and the recompute below leaves an inverted field's explicit value
	// alone.
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			inverseRegistry := computed.GetMethodRegistry()
			for fieldName, value := range filteredValues {
				field, ok := modelDef.Fields()[fieldName]
				if !ok || field.Inverse() == "" {
					continue
				}
				inverseFunc, ok := inverseRegistry.GetInverse(model, fieldName)
				if !ok {
					continue
				}
				for _, id := range ids {
					record := map[string]interface{}{"id": id, fieldName: value}
					if err := inverseFunc(ctx, id, record); err != nil {
						return fmt.Errorf("inverse %s.%s for record %d: %w", model, fieldName, id, err)
					}
				}
			}
		}
	}

	// Trigger recomputation for computed fields that depend on changed fields
	if reg != nil && recomputeMgr != nil {
		if modelDef, ok := reg.Get(model); ok {
			// Mark dependents for recomputation for each changed field
			for changedField := range filteredValues {
				// Skip system fields
				if isAuditField(changedField) {
					continue
				}
				recomputeMgr.MarkDependents(model, changedField, ids)
			}

			// Also mark all stored computed fields for recomputation
			// This ensures fields that compute from DB queries are recalculated
			for fieldName, field := range modelDef.Fields() {
				if field.Compute() != "" && field.Store() {
					// A stored computed field with an inverse was written
					// explicitly: Odoo treats that value as authoritative, so
					// the compute must not clobber it in the same write.
					if _, written := filteredValues[fieldName]; written && field.Inverse() != "" {
						continue
					}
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

	invalidateCache(ctx, model, ids)

	return nil
}

func coerceInt64(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int:
		return int64(v), true
	case int8:
		return int64(v), true
	case int16:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case uint:
		return int64(v), uint64(v) <= uint64(^uint64(0)>>1)
	case uint8:
		return int64(v), true
	case uint16:
		return int64(v), true
	case uint32:
		return int64(v), true
	case uint64:
		return int64(v), v <= uint64(^uint64(0)>>1)
	case float64:
		return int64(v), v == float64(int64(v))
	case string:
		parsed, err := strconv.ParseInt(v, 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

// validateRelationalCompanyConsistency enforces the common Odoo invariant
// that a company-aware many2one target belongs to the same explicitly selected
// company as the source write. Models without company_id remain shared.
func validateRelationalCompanyConsistency(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, values map[string]interface{}) error {
	source, ok := reg.Get(model)
	if !ok || source.Fields()["company_id"] == nil {
		return nil
	}
	rawCompany, ok := values["company_id"]
	if !ok || rawCompany == nil {
		return nil
	}
	companyID, ok := coerceInt64(rawCompany)
	if !ok || companyID <= 0 {
		return nil
	}
	for name, rawID := range values {
		field, exists := source.Fields()[name]
		if !exists || field.Type() != "many2one" || field.Relation() == "" || rawID == nil {
			continue
		}
		target, exists := reg.Get(field.Relation())
		if !exists || target.Fields()["company_id"] == nil {
			continue
		}
		targetID, valid := coerceInt64(rawID)
		if !valid || targetID <= 0 {
			continue
		}
		var targetCompany *int64
		table := strings.ReplaceAll(field.Relation(), ".", "_")
		if err := dbPool.QueryRow(ctx, fmt.Sprintf(`SELECT company_id FROM "%s" WHERE id = $1`, table), targetID).Scan(&targetCompany); err != nil {
			return fmt.Errorf("failed to validate company for %s: %w", name, err)
		}
		if targetCompany != nil && *targetCompany != companyID {
			return fmt.Errorf("company mismatch: %s belongs to company %d, expected %d", name, *targetCompany, companyID)
		}
	}
	return nil
}

// validateMany2oneWriteCompanyIsolation enforces the multi-company invariant for
// direct many2one column writes that keep a record in its current company (the
// write does not set company_id). A non-superuser may only point a company-aware
// many2one field at a target whose company is in their explicit membership set
// and matches the current company of every updated record. This closes the gap
// where a caller who already knows an out-of-scope target id could repoint an
// own-company record at another company's record without triggering the
// validateRelationalCompanyConsistency check (which only runs when company_id is
// part of the write). It mirrors the many2many/one2many relation-link guards;
// shared targets (company_id NULL/0), models without a company_id field, and
// superusers are exempt.
func validateMany2oneWriteCompanyIsolation(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, ids []int64, values map[string]interface{}) error {
	if len(ids) == 0 || dbPool == nil || reg == nil || security.IsSuperuser(ctx) {
		return nil
	}
	if _, hasSecurity := security.FromContext(ctx); !hasSecurity {
		return nil
	}
	// When the write also moves the record to a new company, the target is already
	// validated against that new company by validateRelationalCompanyConsistency.
	if rawCompany, ok := values["company_id"]; ok && rawCompany != nil {
		return nil
	}
	source, ok := reg.Get(model)
	if !ok {
		return nil
	}
	for name, rawID := range values {
		field, exists := source.Fields()[name]
		if !exists || field.Type() != "many2one" || field.Relation() == "" || rawID == nil {
			continue
		}
		target, exists := reg.Get(field.Relation())
		if !exists || target.Fields()["company_id"] == nil {
			continue
		}
		targetID, valid := coerceInt64(rawID)
		if !valid || targetID <= 0 {
			continue
		}
		// Reject targets outside the caller's membership set first, matching the
		// error a caller would get from the relation-link guards.
		if err := validateRelationTargetCompanyAccess(ctx, dbPool, reg, field.Relation(), targetID); err != nil {
			return fmt.Errorf("write of many2one field %s: %w", name, err)
		}
		for _, id := range ids {
			if err := validateRelationCompanyMatch(ctx, dbPool, reg, model, id, field.Relation(), targetID); err != nil {
				return fmt.Errorf("write of many2one field %s: %w", name, err)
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
	colName := many2oneColumnName(fieldName)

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
