package models

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

// saleOrderLineInvoiceRelTable is the junction behind the reference's
// account.move.line.sale_line_ids / sale.order.line.invoice_lines many2many.
// Its columns follow the reference: invoice_line_id first, order_line_id
// second. The sales module's migration 000009 creates it.
const saleOrderLineInvoiceRelTable = "sale_order_line_invoice_rel"

// RecomputeSaleLineQtyInvoiced stores sale.order.line.qty_invoiced as core
// sale's _compute_qty_invoiced does: it sums the quantities of the invoice
// lines the order line is linked to, adding an out_invoice line and subtracting
// an out_refund line, and skips the lines of cancelled moves. The link is
// sale_order_line_invoice_rel, written when create_invoices builds the draft
// invoice; a move that changes state therefore only has to trigger this
// recompute for the order lines it touches, and a cancelled invoice's quantity
// drops out while a posted one stays in.
//
// The reference treats a line of a cancelled move as invoiced again when its
// payment_state is 'invoicing_legacy'; godo has no legacy invoicing state, so
// every cancelled move is excluded. godo has no out_refund flow yet either, so
// the subtraction is expressed for parity but cannot be reached. A zero id is
// a no-op so callers can pass an unset link without a branch.
func RecomputeSaleLineQtyInvoiced(ctx context.Context, pool *db.Pool, saleLineID int64) error {
	if saleLineID == 0 {
		return nil
	}
	const sql = `UPDATE sale_order_line l
		SET qty_invoiced = COALESCE((
			SELECT SUM(
				CASE WHEN m.move_type = 'out_refund' THEN -ml.quantity ELSE ml.quantity END
			)
			FROM sale_order_line_invoice_rel rel
			JOIN account_move_line ml ON ml.id = rel.invoice_line_id
			JOIN account_move m ON m.id = ml.move_id
			WHERE rel.order_line_id = l.id
			  AND COALESCE(m.state, '') <> 'cancel'
		), 0)
		WHERE l.id = $1`
	if _, err := pool.Exec(ctx, sql, saleLineID); err != nil {
		return fmt.Errorf("failed to recompute sale.order.line %d qty_invoiced: %w", saleLineID, err)
	}
	return nil
}

// saleLineIDsForMoveIDs returns the distinct sale.order.line ids linked to
// any of the given account.move ids through the invoice-line junction. It is
// the lookup both the state-change recompute and the unlink pre-delete capture
// use: the capture has to run before the move's delete cascades the junction
// rows away, so it cannot look the links up afterwards.
func saleLineIDsForMoveIDs(ctx context.Context, pool *db.Pool, moveIDs []int64) ([]int64, error) {
	if len(moveIDs) == 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx,
		`SELECT DISTINCT rel.order_line_id
		 FROM `+saleOrderLineInvoiceRelTable+` rel
		 JOIN `+accountMoveLineTable+` ml ON ml.id = rel.invoice_line_id
		 WHERE ml.move_id = ANY($1)`, moveIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to find sale.order.lines linked to moves %v: %w", moveIDs, err)
	}
	defer rows.Close()
	var lineIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan a sale.order.line linked to moves %v: %w", moveIDs, err)
		}
		lineIDs = append(lineIDs, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read sale.order.lines linked to moves %v: %w", moveIDs, err)
	}
	return lineIDs, nil
}

// recomputeSaleLineQtyInvoicedForMoves refreshes qty_invoiced on every
// sale.order.line linked to any of the given account.move ids. It is the hook
// account.move's state changes call (action_post, button_cancel) so the order
// line follows the invoice without the move having to know which lines it
// covers. Unknown moves and unlinked moves select nothing, so the call is
// harmless for a move created outside the sale invoice flow.
func recomputeSaleLineQtyInvoicedForMoves(ctx context.Context, pool *db.Pool, moveIDs []int64) error {
	lineIDs, err := saleLineIDsForMoveIDs(ctx, pool, moveIDs)
	if err != nil {
		return err
	}
	for _, id := range lineIDs {
		if err := RecomputeSaleLineQtyInvoiced(ctx, pool, id); err != nil {
			return err
		}
	}
	return nil
}

// registerAccountMoveUnlinkPostDelete wires account.move's unlink to the
// qty_invoiced recompute. Deleting a move cascades its account_move_line rows
// and, through sale_order_line_invoice_rel's ON DELETE CASCADE, the links to
// the order lines it invoiced; the foreign key alone leaves qty_invoiced at
// its old value, where the reference's stored compute drops the deleted
// invoice's quantity. The pre-delete step captures the linked order lines
// while the junction still exists, and the post-delete step refreshes them
// once the move is gone. The reference stores qty_invoiced through the
// sale.order.line.invoice_lines many2many, so any move unlink -- draft or not
// -- re-derives it from the surviving links; godo recomputes the same way.
func registerAccountMoveUnlinkPostDelete() {
	operations.RegisterUnlinkPostDelete(accountMoveModel,
		func(ctx context.Context, pool *db.Pool, reg *registry.Registry, ids []int64) (interface{}, error) {
			return saleLineIDsForMoveIDs(ctx, pool, ids)
		},
		func(ctx context.Context, pool *db.Pool, reg *registry.Registry, ids []int64, pre interface{}) error {
			lineIDs, ok := pre.([]int64)
			if !ok {
				return nil
			}
			for _, lineID := range lineIDs {
				if err := RecomputeSaleLineQtyInvoiced(ctx, pool, lineID); err != nil {
					return err
				}
			}
			return nil
		})
}
