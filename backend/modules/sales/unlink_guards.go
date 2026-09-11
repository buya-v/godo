package sales

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	operations.RegisterUnlinkGuard("sale.order", guardSaleOrderUnlink)
}

// guardSaleOrderUnlink reproduces sale.order.unlink: a quotation that has been
// sent or a sales order that has been confirmed cannot be deleted until it is
// cancelled. The reference raises UserError; godo returns a ClassifiedError
// carrying the same class so an Odoo client can branch on error.data.name.
func guardSaleOrderUnlink(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, ids []int64) error {
	var locked int
	err := dbPool.QueryRow(ctx,
		`SELECT COUNT(*) FROM sale_order WHERE id = ANY($1) AND state NOT IN ('draft', 'cancel')`,
		ids).Scan(&locked)
	if err != nil {
		// Without the states the rule cannot be checked; refusing is safer than
		// deleting orders it might have protected.
		return fmt.Errorf("check sale.order states before unlink: %w", err)
	}
	if locked > 0 {
		return &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: "You can not delete a sent quotation or a confirmed sales order. You must first cancel it.",
		}
	}
	return nil
}
