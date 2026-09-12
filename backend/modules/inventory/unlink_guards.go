package inventory

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	operations.RegisterUnlinkGuard("stock.picking", guardPickingUnlink)
}

// guardPickingUnlink reproduces stock.picking.unlink: a transfer that has been
// validated (state done) cannot be deleted until it is reversed, because the
// moves it produced are already reflected in stock. The reference raises
// UserError from _check_reverse; godo returns a ClassifiedError carrying the
// same class so an Odoo client can branch on error.data.name. Any other
// transfer is deletable, and deleting it frees the stock its moves reserved:
// the reference cancels the moves (_action_cancel -> _do_unreserve) before it
// unlinks them. The release runs in the unlink's transaction, so a delete that
// fails afterwards also rolls the release back.
func guardPickingUnlink(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, ids []int64) error {
	var locked int
	err := dbPool.QueryRow(ctx,
		`SELECT COUNT(*) FROM stock_picking WHERE id = ANY($1) AND state = 'done'`,
		ids).Scan(&locked)
	if err != nil {
		// Without the states the rule cannot be checked; refusing is safer than
		// deleting transfers it might have protected.
		return fmt.Errorf("check stock.picking states before unlink: %w", err)
	}
	if locked > 0 {
		return &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: "You cannot cancel a stock move that has been set to 'Done'. Create a return in order to reverse the moves which took place.",
		}
	}
	if _, err := dbPool.Exec(ctx,
		`UPDATE stock_quant q
		 SET reserved_quantity = GREATEST(q.reserved_quantity - r.held, 0), write_date = CURRENT_TIMESTAMP
		 FROM (
		   SELECT m.product_id, m.location_id, SUM(COALESCE(m.quantity, 0)) AS held
		   FROM stock_move m
		   JOIN stock_picking p ON p.id = m.picking_id
		   JOIN stock_picking_type t ON t.id = p.picking_type_id
		   WHERE m.picking_id = ANY($1)
		     AND m.state IN ('assigned', 'partially_available')
		     AND t.code IN ('outgoing', 'internal')
		   GROUP BY m.product_id, m.location_id
		 ) r
		 WHERE q.product_id = r.product_id AND q.location_id = r.location_id`,
		ids); err != nil {
		return fmt.Errorf("release reservations of stock.picking before unlink: %w", err)
	}
	return nil
}
