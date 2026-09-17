-- APP-ACC-001l: store sale.order.effective_date, sale_stock's "Completion
-- date of the first delivery order".
--
-- The pinned reference (sale_stock/models/sale_order.py) declares
-- effective_date as a stored Datetime computed by _compute_effective_date
-- (depends picking_ids.date_done): it filters the order's transfers to those
-- with state 'done' AND location_dest_id.usage = 'customer', maps their
-- date_done and stores min(dates_list, default=False), so an order with no
-- completed customer delivery keeps it unset.
--
-- godo has no stored computes, so the value is maintained when a transfer
-- actually reaches done (completePicking in internal/models re-derives the
-- order's minimum date_done over ALL its done customer transfers). This
-- migration adds the stored column only; the recompute path is the writer.
ALTER TABLE sale_order ADD COLUMN IF NOT EXISTS effective_date TIMESTAMP;

COMMENT ON COLUMN sale_order.effective_date IS
    'Effective Date (sale.order.effective_date): completion date of the first delivery order';
