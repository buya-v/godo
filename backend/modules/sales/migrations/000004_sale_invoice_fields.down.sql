DROP INDEX IF EXISTS idx_sale_advance_payment_inv_order;
DROP TABLE IF EXISTS sale_advance_payment_inv;
ALTER TABLE sale_order_line DROP COLUMN IF EXISTS qty_invoiced;
