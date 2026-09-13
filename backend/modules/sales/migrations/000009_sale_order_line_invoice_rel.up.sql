-- APP-SALE-001: the reference links an invoice line to the sale.order.line(s)
-- it invoices through account.move.line.sale_line_ids, a many2many whose
-- junction is sale_order_line_invoice_rel (invoice line first, order line
-- second); sale.order.line.invoice_lines is its inverse. godo had no such link,
-- so qty_invoiced could only be bumped by create_invoices and had to be zeroed
-- wholesale when an order was cancelled, and cancelling an invoice directly
-- left the order line's qty_invoiced and invoice_status stale.
--
-- sales owns sale.order.line and is where create_invoices lives, so the
-- junction belongs to this module. The column order matches the reference's
-- account.move.line.sale_line_ids field so the same read query works against
-- both systems.
CREATE TABLE IF NOT EXISTS sale_order_line_invoice_rel (
    invoice_line_id INTEGER NOT NULL REFERENCES account_move_line(id) ON DELETE CASCADE,
    order_line_id INTEGER NOT NULL REFERENCES sale_order_line(id) ON DELETE CASCADE,
    PRIMARY KEY (invoice_line_id, order_line_id)
);

CREATE INDEX IF NOT EXISTS idx_sale_order_line_invoice_order ON sale_order_line_invoice_rel(order_line_id, invoice_line_id);

COMMENT ON TABLE sale_order_line_invoice_rel IS 'Many-to-many link between account.move.line and sale.order.line: an invoice line invoices an order line (account.move.line.sale_line_ids / sale.order.line.invoice_lines)';
