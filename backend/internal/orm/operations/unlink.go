package operations

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/db/query"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"

	"github.com/rs/zerolog/log"
)

// Unlink deletes records
func Unlink(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, model string, table string, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	// Check unlink permission
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		hasAccess, err := securityService.CheckAccess(ctx, model, security.PermUnlink, userID)
		if err != nil {
			return fmt.Errorf("failed to check access: %w", err)
		}
		if !hasAccess {
			return accessDenied("no unlink permission on model %s", model)
		}
	}

	// A record rule that hides a record from the caller also forbids deleting it,
	// even when the caller knows the id; the reference raises AccessError
	// (SEC-002c).
	if err := RequireRecordRules(ctx, dbPool, model, table, ids); err != nil {
		return err
	}
	// Deleting a message, follower, activity or attachment needs a writable
	// parent document.
	if err := RequireParentAccess(ctx, dbPool, model, table, ids, ParentWrite); err != nil {
		return err
	}

	// Odoo raises MissingError when an unlink targets ids that no longer exist.
	// The DELETE below matches no rows in that case and reports success, so the
	// caller is told a record was deleted that was never there.
	if err := checkRecordsExist(ctx, dbPool, model, table, ids); err != nil {
		return err
	}

	// A non-superuser may not unlink a company-scoped record that belongs to a
	// company outside their explicit membership set, even when the model-level
	// unlink permission is granted.
	if err := validateTargetRecordsCompanyMembership(ctx, dbPool, reg, model, ids); err != nil {
		return err
	}

	// Model-specific rules may forbid deleting a record in its current state
	// (the reference's sale.order.unlink refuses a sent or confirmed order).
	if err := applyUnlinkGuard(ctx, dbPool, reg, model, ids); err != nil {
		return err
	}

	return unlinkRecords(ctx, dbPool, reg, recomputeMgr, model, table, ids)
}

// unlinkRecords deletes records without re-checking unlink permissions. It is
// the shared core used by Unlink and by the `_inherits` delegation cascade,
// where deleting a child record also deletes its linked parent record as an
// authorized side effect of the child unlink.
func unlinkRecords(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, model string, table string, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	// Check bulk operation limit
	if err := CheckBulkLimit(len(ids)); err != nil {
		return err
	}

	// Resolve delegated (`_inherits`) parent IDs before the child rows are
	// removed, so the parent records can be cascaded after the child delete.
	delegatedParentIDs := make(map[string][]int64) // parent model -> parent IDs
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			for parentModel, delegateField := range modelDef.Inherits() {
				parentIDs, err := getParentIDs(ctx, dbPool, table, delegateField, ids)
				if err != nil {
					return fmt.Errorf("failed to resolve delegated parent ids for %s: %w", parentModel, err)
				}
				if len(parentIDs) > 0 {
					delegatedParentIDs[parentModel] = parentIDs
				}
			}
		}
	}

	// Collect parent IDs before deletion for recomputation
	parentIDsMap := make(map[string][]int64) // relation model -> parent IDs
	if reg != nil && recomputeMgr != nil {
		if modelDef, ok := reg.Get(model); ok {
			for fieldName, field := range modelDef.Fields() {
				if field.Type() == "many2one" && field.Relation() != "" {
					parentIDs, err := getParentIDs(ctx, dbPool, table, fieldName, ids)
					if err != nil {
						log.Warn().Err(err).Str("field", fieldName).Msg("Failed to get parent IDs before unlink")
						continue
					}
					if len(parentIDs) > 0 {
						parentIDsMap[field.Relation()] = parentIDs
					}
				}
			}
		}
	}

	// Build DELETE query
	builder := query.NewBuilder(table)

	// Add WHERE clause for IDs
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}
	builder.Where(fmt.Sprintf("id IN (%s)", strings.Join(placeholders, ", ")), args...)

	// Check for foreign key constraints before deletion
	// This provides better error messages than database-level errors
	if err := checkForeignKeyConstraints(ctx, dbPool, table, ids); err != nil {
		return fmt.Errorf("cannot delete records: %w", err)
	}

	// A model's post-delete step may need to capture references that the
	// DELETE's ON DELETE CASCADE removes -- account.move's link to the order
	// lines it invoiced is one. Take that snapshot before the DELETE, in the
	// same transaction, and hand it to the step once the rows are gone.
	var postDeleteHook unlinkPostDeleteHook
	var postDeletePre interface{}
	if hook, ok := unlinkPostDeleteHookFor(model); ok {
		postDeleteHook = hook
		if hook.preDelete != nil {
			pre, err := hook.preDelete(ctx, dbPool, reg, ids)
			if err != nil {
				return fmt.Errorf("failed to capture %s unlink pre-delete state: %w", model, err)
			}
			postDeletePre = pre
		}
	}

	// Build query
	sql, queryArgs := builder.BuildDelete()

	// Execute query
	// Note: PostgreSQL handles cascade deletes automatically via ON DELETE CASCADE
	// defined in foreign key constraints, so we don't need to manually handle them
	_, err := dbPool.Exec(ctx, sql, queryArgs...)
	if err != nil {
		// Check if error is due to foreign key constraint violation
		if strings.Contains(err.Error(), "foreign key") || strings.Contains(err.Error(), "violates foreign key constraint") {
			return fmt.Errorf("cannot delete records: records are referenced by other records (foreign key constraint)")
		}
		return fmt.Errorf("failed to delete records: %w", err)
	}

	// Run the model's post-delete step now that the rows and their cascades are
	// gone, still inside the caller's transaction so a failure rolls the delete
	// back with it.
	if postDeleteHook.postDelete != nil {
		if err := postDeleteHook.postDelete(ctx, dbPool, reg, ids, postDeletePre); err != nil {
			return fmt.Errorf("failed to run %s unlink post-delete step: %w", model, err)
		}
	}

	// The reference's BaseModel.unlink deletes the record's ir.attachment rows,
	// so an attachment never outlives its resource with a dangling
	// res_model/res_id. godo kept them, and only the reference behavior is
	// observable over search_read on a now-missing res_id.
	if err := deleteRecordAttachments(ctx, dbPool, model, ids); err != nil {
		return err
	}

	// godo stores some many2many fields (ir.ui.menu.groups_id) in a PostgreSQL
	// array column with no foreign key, so deleting the related record does not
	// cascade the way the reference's junction row does. Remove the deleted ids
	// from every such array so a read stops returning a dangling reference.
	if err := scrubArrayStoredReferences(ctx, dbPool, reg, model, ids); err != nil {
		return fmt.Errorf("failed to remove deleted %s records from array-stored many2many fields: %w", model, err)
	}

	// Trigger recomputation on parent records after deletion
	if reg != nil && recomputeMgr != nil {
		for parentModelName, parentIDs := range parentIDsMap {
			if parentModel, ok := reg.Get(parentModelName); ok {
				parentTable := strings.ReplaceAll(parentModel.Name(), ".", "_")
				for parentFieldName, parentField := range parentModel.Fields() {
					if parentField.Compute() != "" && parentField.Store() {
						recomputeMgr.MarkForRecompute(parentModel.Name(), parentFieldName, parentIDs)
					}
				}
				if err := recomputeMgr.ProcessPending(ctx, parentModel.Name(), parentTable, 10); err != nil {
					log.Warn().Err(err).Str("parent_model", parentModel.Name()).Msg("Failed to recompute parent fields after unlink")
				}
			}
		}
	}

	invalidateCache(ctx, model, ids)

	// Cascade deletion to delegated parents now that the child rows are gone.
	for parentModel, parentIDs := range delegatedParentIDs {
		parentTable, err := delegatedParentTable(reg, parentModel)
		if err != nil {
			return fmt.Errorf("failed to resolve delegated parent table for %s: %w", parentModel, err)
		}
		if err := unlinkRecords(ctx, dbPool, reg, recomputeMgr, parentModel, parentTable, parentIDs); err != nil {
			return fmt.Errorf("failed to unlink delegated parent %s: %w", parentModel, err)
		}
	}

	return nil
}

// deleteRecordAttachments removes every attachment linked to the deleted
// records through res_model/res_id. The reference does this in
// BaseModel.unlink for every model, so an attachment cannot survive the record
// it hangs off. Calling it on ir.attachment itself is a no-op.
func deleteRecordAttachments(ctx context.Context, dbPool *db.Pool, model string, ids []int64) error {
	if model == "ir.attachment" || len(ids) == 0 {
		return nil
	}
	if _, err := dbPool.Exec(ctx, "DELETE FROM ir_attachment WHERE res_model = $1 AND res_id = ANY($2)", model, ids); err != nil {
		return fmt.Errorf("failed to delete attachments of %s records: %w", model, err)
	}
	return nil
}

// UnlinkOne deletes a single record
func UnlinkOne(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, model string, table string, id int64) error {
	return Unlink(ctx, dbPool, reg, recomputeMgr, model, table, []int64{id})
}

// checkForeignKeyConstraints checks if records can be safely deleted
// by querying information_schema for foreign key relationships
func checkForeignKeyConstraints(ctx context.Context, dbPool *db.Pool, table string, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	// Query information_schema to find foreign key constraints that reference this table
	query := `
		SELECT 
			tc.table_name AS referencing_table,
			kcu.column_name AS referencing_column,
			rc.delete_rule
		FROM information_schema.table_constraints AS tc
		JOIN information_schema.key_column_usage AS kcu
			ON tc.constraint_name = kcu.constraint_name
			AND tc.table_schema = kcu.table_schema
		JOIN information_schema.referential_constraints AS rc
			ON tc.constraint_name = rc.constraint_name
			AND tc.table_schema = rc.constraint_schema
		JOIN information_schema.constraint_column_usage AS ccu
			ON rc.unique_constraint_name = ccu.constraint_name
			AND rc.unique_constraint_schema = ccu.constraint_schema
		WHERE tc.constraint_type = 'FOREIGN KEY'
			AND ccu.table_name = $1
			AND rc.delete_rule != 'CASCADE'
			AND rc.delete_rule != 'SET NULL'
	`

	rows, err := dbPool.Query(ctx, query, table)
	if err != nil {
		// If query fails, continue (might be permission issue or schema not available)
		// Database will enforce constraints anyway
		return nil
	}
	defer rows.Close()

	var blockingConstraints []string
	for rows.Next() {
		var refTable, refColumn, deleteRule string
		if err := rows.Scan(&refTable, &refColumn, &deleteRule); err != nil {
			continue
		}

		// Check if there are any records in the referencing table
		checkQuery := fmt.Sprintf(`
			SELECT COUNT(*) FROM %s WHERE %s = ANY($1::bigint[])
		`, refTable, refColumn)

		var count int
		err := dbPool.QueryRow(ctx, checkQuery, ids).Scan(&count)
		if err != nil {
			// If check fails, continue (table might not exist or permission issue)
			continue
		}

		if count > 0 {
			blockingConstraints = append(blockingConstraints, fmt.Sprintf("%s.%s", refTable, refColumn))
		}
	}

	if len(blockingConstraints) > 0 {
		return fmt.Errorf("records are referenced by: %s", strings.Join(blockingConstraints, ", "))
	}

	return nil
}

// CanUnlink checks if records can be deleted
func CanUnlink(ctx context.Context, dbPool *db.Pool, model string, table string, ids []int64) (bool, error) {
	if len(ids) == 0 {
		return true, nil
	}

	// Check permissions
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		hasAccess, err := securityService.CheckAccess(ctx, model, security.PermUnlink, userID)
		if err != nil {
			return false, fmt.Errorf("failed to check access: %w", err)
		}
		if !hasAccess {
			return false, accessDenied("no unlink permission on model %s", model)
		}
	}

	// Check for foreign key constraints
	if err := checkForeignKeyConstraints(ctx, dbPool, table, ids); err != nil {
		return false, err
	}

	return true, nil
}
