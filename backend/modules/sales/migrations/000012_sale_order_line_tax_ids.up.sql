-- ACC-TAX-003: the reference links a sale.order.line to the account.tax rows
-- applied to it through sale.order.line.tax_id, a many2many. godo modelled no
-- order-line taxes, so price_tax was a constant 0 and price_total equalled
-- price_subtotal. This adds the junction and, with the compute in
-- modules/sales/logic.go, makes price_tax the sum of the linked percent taxes
-- (mirroring ACC-TAX-001's account.move.line tax_ids).
--
-- sales depends on accounting, whose 000011 migration creates account_tax, so
-- the foreign key resolves on a fresh install and on an existing database.
CREATE TABLE IF NOT EXISTS sale_order_line_account_tax_rel (
    sale_order_line_id INTEGER NOT NULL REFERENCES sale_order_line(id) ON DELETE CASCADE,
    account_tax_id INTEGER NOT NULL REFERENCES account_tax(id) ON DELETE CASCADE,
    PRIMARY KEY (sale_order_line_id, account_tax_id)
);

CREATE INDEX IF NOT EXISTS idx_sale_order_line_account_tax_tax ON sale_order_line_account_tax_rel(account_tax_id, sale_order_line_id);

COMMENT ON TABLE sale_order_line_account_tax_rel IS 'Many-to-many link between sale.order.line and account.tax: the taxes applied to the line (sale.order.line.tax_ids, the reference''s tax_id)';
