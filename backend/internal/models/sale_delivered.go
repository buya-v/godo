package models

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
)

// RecomputeSaleLineQtyDelivered stores sale.order.line.qty_delivered as
// sale_stock's _compute_qty_delivered / _get_outgoing_incoming_moves does for a
// line whose qty_delivered_method is stock_move: it sums the line's done moves.
// A done move out to a customer adds; a done move back from the customer
// subtracts only when to_refund is set, since a return that merely puts stock
// back does not lower the delivered quantity. A move that reverses another
// (origin_returned_move_id set) is only outgoing itself when to_refund is set,
// matching the reference's `not origin_returned_move_id or to_refund` guard.
// Cancelled moves and moves of another product are excluded, as the reference
// filters them; godo has no scrapped column or inter-company transit location,
// so neither can appear in the sum. The line's product is compared in SQL so a
// move that was re-pointed at another product cannot count, matching the
// reference's `self.product_id == r.product_id`.
//
// The reference stores the field, so a domain can filter, group and sort on it;
// godo derives it here instead of computing it on read. A zero id is a no-op so
// callers can pass an unset move.sale_line_id without a branch.
func RecomputeSaleLineQtyDelivered(ctx context.Context, pool *db.Pool, saleLineID int64) error {
	if saleLineID == 0 {
		return nil
	}
	const sql = `UPDATE sale_order_line l
		SET qty_delivered = COALESCE((
			SELECT SUM(
				CASE
					WHEN COALESCE(dst.usage, '') = 'customer'
					     AND (m.origin_returned_move_id IS NULL OR m.to_refund) THEN m.quantity
					WHEN m.origin_returned_move_id IS NOT NULL
					     AND m.to_refund
					     AND COALESCE(src.usage, '') = 'customer' THEN -m.quantity
					ELSE 0
				END
			)
			FROM stock_move m
			LEFT JOIN stock_location dst ON dst.id = m.location_dest_id
			LEFT JOIN stock_location src ON src.id = m.location_id
			WHERE m.sale_line_id = l.id
			  AND m.state = 'done'
			  AND m.product_id = l.product_id
		), 0)
		WHERE l.id = $1`
	if _, err := pool.Exec(ctx, sql, saleLineID); err != nil {
		return fmt.Errorf("failed to recompute sale.order.line %d qty_delivered: %w", saleLineID, err)
	}
	return nil
}
