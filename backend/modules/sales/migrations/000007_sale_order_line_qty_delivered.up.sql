-- APP-SALE-001: sale_stock stores sale.order.line.qty_delivered, so a domain
-- can filter, group and sort on it. godo computed it on read, which made the
-- column unsearchable. This migration adds the stored column and backfills it
-- from the same done-move sum the read-time compute used.
--
-- The reference's _compute_qty_delivered / _get_outgoing_incoming_moves for a
-- line whose qty_delivered_method is stock_move: a done move out to a customer
-- adds; a done move back from the customer subtracts only when to_refund is
-- set, since a return that merely puts stock back does not lower the delivered
-- quantity. A reversing move (origin_returned_move_id set) is outgoing itself
-- only when to_refund is set. Cancelled moves and moves of another product are
-- excluded. The product is compared in SQL so a move re-pointed at another
-- product cannot count.
ALTER TABLE sale_order_line ADD COLUMN IF NOT EXISTS qty_delivered NUMERIC(15, 4) NOT NULL DEFAULT 0.0;

-- The backfill is guarded because sales does not depend on inventory: on a
-- database where the stock tables are not installed the column stays at its
-- default, which is the correct sum of zero moves. The same formula runs in
-- RecomputeSaleLineQtyDelivered when a linked move is later validated,
-- cancelled or returned.
DO $$
BEGIN
    IF to_regclass('public.stock_move') IS NOT NULL
       AND to_regclass('public.stock_location') IS NOT NULL THEN
        UPDATE sale_order_line l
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
        ), 0);
    END IF;
END $$;
