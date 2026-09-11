package operations

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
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

// inferredJunction is the pre-declaration behaviour, kept for many2many fields
// that do not declare their table: the name is inferred and several column
// layouts are tried in turn.
type inferredJunction struct {
	table, model, relationModel string
}

func (j inferredJunction) add(ctx context.Context, dbPool *db.Pool, recordID, relatedID int64) error {
	return addMany2manyRelation(ctx, dbPool, j.table, j.model, j.relationModel, recordID, relatedID)
}

func (j inferredJunction) remove(ctx context.Context, dbPool *db.Pool, recordID, relatedID int64) error {
	return removeMany2manyRelation(ctx, dbPool, j.table, recordID, relatedID)
}

func (j inferredJunction) replace(ctx context.Context, dbPool *db.Pool, recordID int64, relatedIDs []int64) error {
	return replaceMany2manyRelations(ctx, dbPool, j.table, j.model, j.relationModel, recordID, relatedIDs)
}

func many2manyStoreFor(model, relationModel, fieldName string, field *registry.Field) many2manyStore {
	if j, ok := junctionFor(field); ok {
		return j
	}
	return inferredJunction{table: getJunctionTableName(model, relationModel, fieldName), model: model, relationModel: relationModel}
}
