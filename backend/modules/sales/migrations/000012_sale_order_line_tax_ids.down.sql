-- Reverses 000012: without the junction sale.order.line has no taxes, so
-- price_tax goes back to 0 and price_total to price_subtotal.
DROP TABLE IF EXISTS sale_order_line_account_tax_rel;
