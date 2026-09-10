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

// checkRecordsExist returns a *MissingRecordsError naming every id in ids that
// has no row in table.
//
// This is deliberately an existence check and not a visibility check: a record
// the caller cannot see through a record rule still exists, and Odoo reports
// that as an access error rather than a missing one. Keeping the two separate
// stops this check from turning "you may not touch this" into "this is gone".
func checkRecordsExist(ctx context.Context, dbPool *db.Pool, model, table string, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	rows, err := dbPool.Query(ctx, fmt.Sprintf(`SELECT id FROM %s WHERE id = ANY($1)`, table), ids)
	if err != nil {
		return fmt.Errorf("failed to check records exist: %w", err)
	}
	defer rows.Close()

	found := make(map[int64]bool, len(ids))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("failed to check records exist: %w", err)
		}
		found[id] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to check records exist: %w", err)
	}

	var missing []int64
	for _, id := range ids {
		if !found[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return &MissingRecordsError{Model: model, IDs: missing}
	}
	return nil
}
