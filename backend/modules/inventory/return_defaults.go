package inventory

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	// The reference's stock.return.picking fills product_return_moves on
	// create from the done picking's moves and refuses anything not done, so
	// the wizard is created with one line per returnable move.
	operations.RegisterCreateDefaults("stock.return.picking", defaultStockReturnPickingMoves)
}

// defaultStockReturnPickingMoves reproduces the create-time half of
// stock.return.picking._compute_moves_locations: a wizard over a done picking
// gets one line per non-cancelled move (product and original move), each with
// quantity 0 until the operator fills it in. A picking that is not done raises
// the reference's UserError, and one with no returnable move raises its "no
// products to return" error rather than creating an empty wizard.
func defaultStockReturnPickingMoves(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, values map[string]interface{}) error {
	pickingID, ok := stockRefID(values["picking_id"])
	if !ok || pickingID == 0 {
		return nil
	}

	var state string
	err := dbPool.QueryRow(ctx, `SELECT state FROM stock_picking WHERE id = $1`, pickingID).Scan(&state)
	if err != nil {
		// A missing picking is the INSERT's foreign-key error to report; do
		// not mask it with a lookup failure.
		return nil
	}
	if state != "done" {
		return &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: "You may only return Done pickings.",
		}
	}

	rows, err := dbPool.Query(ctx,
		`SELECT id, product_id FROM stock_move
		 WHERE picking_id = $1 AND state <> 'cancel'
		 ORDER BY id`, pickingID)
	if err != nil {
		return fmt.Errorf("load returnable moves of picking %d: %w", pickingID, err)
	}
	defer rows.Close()

	var lines []interface{}
	for rows.Next() {
		var moveID int64
		var productID *int64
		if err := rows.Scan(&moveID, &productID); err != nil {
			return fmt.Errorf("scan returnable move of picking %d: %w", pickingID, err)
		}
		if productID == nil {
			continue
		}
		lines = append(lines, []interface{}{0, 0, map[string]interface{}{
			"product_id": *productID,
			"move_id":    moveID,
			"quantity":   0.0,
			// stock_account's StockReturnPickingLine defaults to_refund true,
			// so a wizard line subtracts from qty_delivered unless cleared.
			"to_refund": true,
		}})
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read returnable moves of picking %d: %w", pickingID, err)
	}
	if len(lines) == 0 {
		return &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: "No products to return (only lines in Done state and not fully returned yet can be returned).",
		}
	}
	values["product_return_moves"] = lines
	return nil
}

// stockRefID accepts the shapes a many2one value can arrive in: a bare number,
// a JSON number, or a recordset pair such as [id, "display name"].
func stockRefID(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case float32:
		return int64(v), true
	case float64:
		return int64(v), v == float64(int64(v))
	case json.Number:
		parsed, err := v.Int64()
		return parsed, err == nil
	case []interface{}:
		if len(v) == 0 {
			return 0, false
		}
		return stockRefID(v[0])
	case []int64:
		if len(v) == 0 {
			return 0, false
		}
		return v[0], true
	default:
		return 0, false
	}
}
