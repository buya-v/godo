package models

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

// onlyDraftJournalEntriesMessage is the reference's UserError from
// account.move.button_cancel when a move cannot be cancelled because it is not
// a draft (already cancelled, or posted and left posted by the caller's path).
const onlyDraftJournalEntriesMessage = "Only draft journal entries can be cancelled."

// registerAccountMoveCancelMethods registers account.move.button_cancel, the
// method the reference's sale.order._action_cancel calls on each draft invoice
// before writing the order's state. The reference also resets a posted move to
// draft first (button_draft) and clears its payments; godo has no posting flow,
// so button_cancel only accepts drafts and raises the reference's UserError for
// anything else. Selecting the drafts is therefore the caller's job, exactly as
// it is for the reference's _action_cancel.
func registerAccountMoveCancelMethods(dbPool *db.Pool, reg *registry.Registry) {
	if reg == nil || !reg.Exists(accountMoveModel) {
		return
	}
	methodRegistry := registry.GetMethodRegistry()
	methodRegistry.Register(accountMoveModel, "button_cancel", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return true, nil
		}
		pool := poolFor(ctx, dbPool)
		states, err := accountMoveStates(ctx, pool, ids)
		if err != nil {
			return nil, err
		}
		if len(states) != len(ids) {
			return nil, &operations.ClassifiedError{
				Class:   operations.OdooUserError,
				Message: "Record does not exist or has been deleted.",
			}
		}
		for _, state := range states {
			if state != "draft" {
				return nil, &operations.ClassifiedError{
					Class:   operations.OdooUserError,
					Message: onlyDraftJournalEntriesMessage,
				}
			}
		}
		if err := cancelAccountMoves(ctx, pool, reg, ids); err != nil {
			return nil, err
		}
		return true, nil
	})
}

// cancelAccountMoves writes state 'cancel' on the given journal entries. It is
// the state write at the end of the reference's button_cancel, shared by the
// registered method and the sale order cancel path.
func cancelAccountMoves(ctx context.Context, pool *db.Pool, reg *registry.Registry, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	if err := operations.Write(ctx, pool, reg, nil, nil, accountMoveModel, accountMoveTable, ids,
		map[string]interface{}{"state": "cancel"}); err != nil {
		return fmt.Errorf("failed to cancel journal entries: %w", err)
	}
	return nil
}

// accountMoveStates reads the state of each id. A missing id contributes no
// row, so the caller can compare the length with the request.
func accountMoveStates(ctx context.Context, pool *db.Pool, ids []int64) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT state FROM `+accountMoveTable+` WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to read journal entry states: %w", err)
	}
	defer rows.Close()
	var states []string
	for rows.Next() {
		var state sql.NullString
		if err := rows.Scan(&state); err != nil {
			return nil, fmt.Errorf("failed to scan journal entry state: %w", err)
		}
		states = append(states, state.String)
	}
	return states, rows.Err()
}
