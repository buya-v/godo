-- Reverses 000016: sale.order.line's taxes field is tax_ids again, so the
-- stored arches and the relation table comment go back to the old name.
UPDATE ir_ui_view
   SET arch = replace(arch, 'name="tax_id"', 'name="tax_ids"')
 WHERE model = 'sale.order.line'
   AND arch LIKE '%name="tax_id"%';

COMMENT ON TABLE sale_order_line_account_tax_rel IS
    'Many-to-many link between sale.order.line and account.tax: the taxes applied to the line (sale.order.line.tax_ids, the reference''s tax_id)';
