-- Reverses 000015: a line no longer stores the method that maintains its
-- delivered quantity.
ALTER TABLE sale_order_line DROP COLUMN IF EXISTS qty_delivered_method;
