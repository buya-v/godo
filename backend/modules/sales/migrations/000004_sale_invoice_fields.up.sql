-- The invoice step of the sale lifecycle.
--
-- sale.order.line.qty_invoiced (core sale) is the stored quantity already
-- invoiced for a line; sale.order._create_invoices sums it and the reference's
-- invoice_status compares it against the ordered (or delivered) quantity.
--
-- sale.advance.payment.inv is the reference wizard that drives the step. godo
-- models the single-order case with a sale_order_id many2one, so the wizard
-- needs its own table.
ALTER TABLE sale_order_line ADD COLUMN IF NOT EXISTS qty_invoiced NUMERIC(15, 2) NOT NULL DEFAULT 0.0;

CREATE TABLE IF NOT EXISTS sale_advance_payment_inv (
    id SERIAL PRIMARY KEY,
    sale_order_id INTEGER REFERENCES sale_order(id) ON DELETE CASCADE,
    advance_payment_method VARCHAR(50) DEFAULT 'delivered',
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_sale_advance_payment_inv_order ON sale_advance_payment_inv(sale_order_id);
