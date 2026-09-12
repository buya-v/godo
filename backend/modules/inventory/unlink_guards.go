package inventory

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/models"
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
	if err := models.ReleasePickingReservations(ctx, dbPool, ids); err != nil {
		return fmt.Errorf("release reservations of stock.picking before unlink: %w", err)
	}
	return nil
}
