-- APP-SALE-001e: rename sale.order.line's taxes many2many from tax_ids to
-- tax_id so godo matches the pinned reference's own, internally inconsistent
-- naming: the reference's sale.order.line exposes tax_id while its
-- account.move.line exposes tax_ids. godo used to register tax_ids on both
-- models; only the sale.order.line side changes, and account.move.line.tax_ids
-- is deliberately left alone. The field itself is registry metadata, so the
-- stored artifacts that name it are what this migration rewrites:
--   * ir_ui_view.arch for sale.order.line views that render name="tax_ids";
--   * the sale_order_line_account_tax_rel table comment.
--
-- The relation table keeps godo's name sale_order_line_account_tax_rel
-- (the reference calls it account_tax_sale_order_line_rel). A table name is
-- not part of the client-visible API and godo's account.move.line junction is
-- likewise godo-named, so the table is deliberately NOT renamed here.
UPDATE ir_ui_view
   SET arch = replace(arch, 'name="tax_ids"', 'name="tax_id"')
 WHERE model = 'sale.order.line'
   AND arch LIKE '%name="tax_ids"%';

COMMENT ON TABLE sale_order_line_account_tax_rel IS
    'Many-to-many link between sale.order.line and account.tax: the taxes applied to the line (sale.order.line.tax_id, matching the reference)';
