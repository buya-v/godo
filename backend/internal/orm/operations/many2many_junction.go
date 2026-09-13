package operations

import (
	"context"
	"errors"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/jackc/pgx/v5/pgconn"
)

// many2manyStore links and unlinks the records of one many2many field.
type many2manyStore interface {
	add(ctx context.Context, dbPool *db.Pool, recordID, relatedID int64) error
	remove(ctx context.Context, dbPool *db.Pool, recordID, relatedID int64) error
	replace(ctx context.Context, dbPool *db.Pool, recordID int64, relatedIDs []int64) error
}

// declaredJunction is the junction table a many2many field declares with
// registry.Field.SetRelationTable: own references this model's record, other
// the related record. Its SQL names exact columns, so a failure is a real
// failure rather than the next guess in a list.
//
// Before declarations existed, every junction was inferred as
// <model>_<relation>_<field>_rel with first_id/second_id (or id1/id2) columns.
// The tables the migrations actually create -- crm_lead_tag_rel(lead_id,
// tag_id), res_groups_users_rel(uid, gid) and others -- match neither, so a
// write to crm.lead.tag_ids or to res.users.groups_id over JSON-RPC reported
// success, dropped the links and only logged "relation ... does not exist",
// and a read left the field out.
type declaredJunction struct {
	table, own, other string
}

func junctionFor(field *registry.Field) (declaredJunction, bool) {
	if field == nil {
		return declaredJunction{}, false
	}
	table, own, other := field.RelationTable()
	if table == "" || own == "" || other == "" {
		return declaredJunction{}, false
	}
	return declaredJunction{table: table, own: own, other: other}, true
}

func (j declaredJunction) add(ctx context.Context, dbPool *db.Pool, recordID, relatedID int64) error {
	_, err := dbPool.Exec(ctx, fmt.Sprintf(`INSERT INTO "%s" ("%s", "%s") VALUES ($1, $2) ON CONFLICT DO NOTHING`, j.table, j.own, j.other), recordID, relatedID)
	if err != nil {
		// A junction with a foreign key to the relation raises SQLSTATE 23503
		// when the command names an id that does not exist. The reference
		// validates the target first and raises ValidationError, so reclassify
		// the constraint violation into the same class instead of letting a raw
		// server error (-32000) reach the client.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return relationTargetValidationError(relatedID, j.table)
		}
		return fmt.Errorf("failed to link %s %d to %d: %w", j.table, recordID, relatedID, err)
	}
	return nil
}

func (j declaredJunction) remove(ctx context.Context, dbPool *db.Pool, recordID, relatedID int64) error {
	_, err := dbPool.Exec(ctx, fmt.Sprintf(`DELETE FROM "%s" WHERE "%s" = $1 AND "%s" = $2`, j.table, j.own, j.other), recordID, relatedID)
	if err != nil {
		return fmt.Errorf("failed to unlink %s %d from %d: %w", j.table, recordID, relatedID, err)
	}
	return nil
}

func (j declaredJunction) replace(ctx context.Context, dbPool *db.Pool, recordID int64, relatedIDs []int64) error {
	if _, err := dbPool.Exec(ctx, fmt.Sprintf(`DELETE FROM "%s" WHERE "%s" = $1`, j.table, j.own), recordID); err != nil {
		return fmt.Errorf("failed to clear %s for %d: %w", j.table, recordID, err)
	}
	for _, relatedID := range relatedIDs {
		if err := j.add(ctx, dbPool, recordID, relatedID); err != nil {
			return err
		}
	}
	return nil
}

// load returns the related ids of each record in recordIDs, in link order.
func (j declaredJunction) load(ctx context.Context, dbPool *db.Pool, recordIDs []int64) (map[int64][]int64, error) {
	result := make(map[int64][]int64, len(recordIDs))
	if len(recordIDs) == 0 {
		return result, nil
	}
	inClause, args := buildInClause(recordIDs, 1)
	rows, err := dbPool.Query(ctx, fmt.Sprintf(`SELECT "%s", "%s" FROM "%s" WHERE "%s" IN (%s) ORDER BY "%s", "%s"`,
		j.own, j.other, j.table, j.own, inClause, j.own, j.other), args...)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", j.table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var recordID, relatedID int64
		if err := rows.Scan(&recordID, &relatedID); err != nil {
			return nil, fmt.Errorf("failed to scan %s: %w", j.table, err)
		}
		result[recordID] = append(result[recordID], relatedID)
	}
	return result, rows.Err()
}

// arrayStoredMany2many is a many2many field kept in an INTEGER[] column on the
// model's own row. Odoo keeps ir.ui.menu.groups_id in the ir_ui_menu_group_rel
// junction table, but godo's schema stores it in ir_ui_menu.groups_id, so the
// Odoo commands have to update that column for create/write to be observable
// through the existing read path.
type arrayStoredMany2many struct {
	table        string
	column       string
	relatedTable string
}

// ensureRelatedExists rejects a command that links an id absent from the
// relation's table. A junction store gets this from its foreign key; an array
// has none, so it is checked explicitly and the write fails like the
// reference's ValidationError instead of storing a dangling id.
func (a arrayStoredMany2many) ensureRelatedExists(ctx context.Context, dbPool *db.Pool, relatedID int64) error {
	return ensureRelationTargetsExist(ctx, dbPool, a.relatedTable, a.relatedTable, []int64{relatedID})
}

// relationTargetValidationError reports a command that names a target id absent
// from the relation's table. The reference raises ValidationError here rather
// than letting a foreign key (or an unrelated SQL failure) surface as a server
// error, so the class travels to JSON-RPC error.data.name where a client
// branches on it. label names the storage the failure is attributed to: a
// declared junction table, or the relation's own table for an array-stored
// field.
func relationTargetValidationError(relatedID int64, label string) error {
	return &ClassifiedError{
		Class:   OdooValidationError,
		Message: fmt.Sprintf("related record %d does not exist in %s", relatedID, label),
	}
}

// ensureRelationTargetsExist rejects any id in relatedIDs missing from table,
// raising the reference's ValidationError before any write runs, so the command
// is atomic. A declared junction's foreign key would otherwise raise a raw
// server error (-32000) where the reference raises ValidationError.
func ensureRelationTargetsExist(ctx context.Context, dbPool *db.Pool, table, label string, relatedIDs []int64) error {
	if len(relatedIDs) == 0 {
		return nil
	}
	inClause, args := buildInClause(relatedIDs, 1)
	rows, err := dbPool.Query(ctx, fmt.Sprintf(`SELECT id FROM "%s" WHERE id IN (%s)`, table, inClause), args...)
	if err != nil {
		return fmt.Errorf("failed to validate %s targets: %w", label, err)
	}
	defer rows.Close()
	existing := make(map[int64]bool, len(relatedIDs))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("failed to scan %s target id: %w", label, err)
		}
		existing[id] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to validate %s targets: %w", label, err)
	}
	for _, relatedID := range relatedIDs {
		if !existing[relatedID] {
			return relationTargetValidationError(relatedID, label)
		}
	}
	return nil
}

func (a arrayStoredMany2many) add(ctx context.Context, dbPool *db.Pool, recordID, relatedID int64) error {
	if err := a.ensureRelatedExists(ctx, dbPool, relatedID); err != nil {
		return err
	}
	_, err := dbPool.Exec(ctx, fmt.Sprintf(
		`UPDATE "%s" SET "%s" = COALESCE("%s", '{}'::integer[]) || $2::integer
		 WHERE id = $1 AND NOT (COALESCE("%s", '{}'::integer[]) @> ARRAY[$2::integer])`,
		a.table, a.column, a.column, a.column), recordID, relatedID)
	if err != nil {
		return fmt.Errorf("failed to link %s %d to %d: %w", a.table, recordID, relatedID, err)
	}
	return nil
}

func (a arrayStoredMany2many) remove(ctx context.Context, dbPool *db.Pool, recordID, relatedID int64) error {
	_, err := dbPool.Exec(ctx, fmt.Sprintf(
		`UPDATE "%s" SET "%s" = array_remove(COALESCE("%s", '{}'::integer[]), $2::integer) WHERE id = $1`,
		a.table, a.column, a.column), recordID, relatedID)
	if err != nil {
		return fmt.Errorf("failed to unlink %s %d from %d: %w", a.table, recordID, relatedID, err)
	}
	return nil
}

// scrub removes relatedIDs from every row's array column. It is the delete-side
// counterpart of add: an INTEGER[] column has no foreign key, so a deleted
// target's id would otherwise stay behind, unlike the reference's junction row
// which cascades on delete.
func (a arrayStoredMany2many) scrub(ctx context.Context, dbPool *db.Pool, relatedIDs []int64) error {
	if len(relatedIDs) == 0 {
		return nil
	}
	_, err := dbPool.Exec(ctx, fmt.Sprintf(
		`UPDATE "%s" SET "%s" = ARRAY(SELECT x FROM unnest(COALESCE("%s", '{}'::integer[])) AS x WHERE x <> ALL($1::integer[]))
		 WHERE COALESCE("%s", '{}'::integer[]) && $1::integer[]`,
		a.table, a.column, a.column, a.column), relatedIDs)
	if err != nil {
		return fmt.Errorf("failed to remove ids %v from %s.%s: %w", relatedIDs, a.table, a.column, err)
	}
	return nil
}

func (a arrayStoredMany2many) replace(ctx context.Context, dbPool *db.Pool, recordID int64, relatedIDs []int64) error {
	for _, relatedID := range relatedIDs {
		if err := a.ensureRelatedExists(ctx, dbPool, relatedID); err != nil {
			return err
		}
	}
	if relatedIDs == nil {
		relatedIDs = []int64{}
	}
	_, err := dbPool.Exec(ctx, fmt.Sprintf(
		`UPDATE "%s" SET "%s" = ARRAY(SELECT x::integer FROM unnest($2::bigint[]) AS x) WHERE id = $1`,
		a.table, a.column), recordID, relatedIDs)
	if err != nil {
		return fmt.Errorf("failed to replace %s for %d: %w", a.table, recordID, err)
	}
	return nil
}

// many2manyStoreFor returns the store that links and unlinks a many2many
// field's records. A field must declare its junction with
// registry.Field.SetRelationTable, or declare itself array-stored
// (ir.ui.menu.groups_id); anything else is a registration error. The former
// inference -- <model>_<relation>_<field>_rel with several guessed column
// layouts -- silently dropped links when the name or columns did not match, so
// it is gone.
func many2manyStoreFor(modelTable, relationTable string, field *registry.Field) (many2manyStore, error) {
	if j, ok := junctionFor(field); ok {
		return j, nil
	}
	if field != nil && field.ArrayStored() {
		if modelTable == "" || relationTable == "" {
			return nil, fmt.Errorf("array-stored many2many field %s needs its model and relation tables", field.Name())
		}
		return arrayStoredMany2many{table: modelTable, column: field.Name(), relatedTable: relationTable}, nil
	}
	if field == nil {
		return nil, fmt.Errorf("many2many field has no declared junction table")
	}
	return nil, fmt.Errorf("many2many field %s has no declared junction table", field.Name())
}

// scrubArrayStoredReferences removes ids (records of model) from every
// array-stored many2many field that points at model. Those fields live in an
// INTEGER[] column with no foreign key, so deleting the target does not remove
// the id the way the reference's junction row cascades on delete.
func scrubArrayStoredReferences(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, ids []int64) error {
	if reg == nil || len(ids) == 0 {
		return nil
	}
	for _, holderModel := range reg.ListAll() {
		holder, ok := reg.Get(holderModel)
		if !ok {
			continue
		}
		for _, field := range holder.Fields() {
			if field.Type() != "many2many" || !field.ArrayStored() || field.Relation() != model {
				continue
			}
			store := arrayStoredMany2many{table: holder.Table(), column: field.Name()}
			if err := store.scrub(ctx, dbPool, ids); err != nil {
				return err
			}
		}
	}
	return nil
}
