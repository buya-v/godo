-- Reverses 000009: without the link godo again records qty_invoiced only from
-- create_invoices and zeroes it wholesale when an order is cancelled, so the
-- junction is dropped.
DROP TABLE IF EXISTS sale_order_line_invoice_rel;
