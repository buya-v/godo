-- Reverses 000007: godo is back to computing sale.order.line.qty_delivered on
-- read, so the stored column is dropped. Existing backfilled values are lost,
-- which is what the pre-migration read-time compute expected.
ALTER TABLE sale_order_line DROP COLUMN IF EXISTS qty_delivered;
