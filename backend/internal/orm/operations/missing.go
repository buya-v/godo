package operations

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
)

// MissingRecordsError reports an operation that targeted record ids which do
// not exist. Odoo raises MissingError for this case; godo previously let the
// UPDATE match zero rows and reported success, so a caller writing to a deleted
// record was told the write had worked.
//
// It carries the ids so callers can map it onto a 404 and name the records.
type MissingRecordsError struct {
	Model string
	IDs   []int64
}

func (e *MissingRecordsError) Error() string {
	ids := make([]string, len(e.IDs))
	for i, id := range e.IDs {
		ids[i] = fmt.Sprintf("%d", id)
	}
	return fmt.Sprintf("record does not exist or has been deleted: %s(%s)", e.Model, strings.Join(ids, ", "))
}

// ExistingIDs returns the ids in ids that have a row in table, in the order
// given -- Odoo's exists(), which filters a recordset down to the records that
// are still there. It is an existence check, not a visibility check: record
// rules do not apply, exactly as in the reference.
func ExistingIDs(ctx context.Context, dbPool *db.Pool, table string, ids []int64) ([]int64, error) {
	existing := make([]int64, 0, len(ids))
	if len(ids) == 0 {
		return existing, nil
	}

	rows, err := dbPool.Query(ctx, fmt.Sprintf(`SELECT id FROM %s WHERE id = ANY($1)`, table), ids)
	if err != nil {
		return nil, fmt.Errorf("failed to check records exist: %w", err)
	}
	defer rows.Close()

	found := make(map[int64]bool, len(ids))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to check records exist: %w", err)
		}
		found[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to check records exist: %w", err)
	}

	for _, id := range ids {
		if found[id] {
			existing = append(existing, id)
		}
	}
	return existing, nil
}

// checkRecordsExist returns a *MissingRecordsError naming every id in ids that
// has no row in table.
//
// This is deliberately an existence check and not a visibility check: a record
// the caller cannot see through a record rule still exists, and Odoo reports
// that as an access error rather than a missing one. Keeping the two separate
// stops this check from turning "you may not touch this" into "this is gone".
func checkRecordsExist(ctx context.Context, dbPool *db.Pool, model, table string, ids []int64) error {
	existing, err := ExistingIDs(ctx, dbPool, table, ids)
	if err != nil {
		return err
	}
	if len(existing) == len(ids) {
		return nil
	}

	present := make(map[int64]bool, len(existing))
	for _, id := range existing {
		present[id] = true
	}
	var missing []int64
	for _, id := range ids {
		if !present[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return &MissingRecordsError{Model: model, IDs: missing}
	}
	return nil
}
