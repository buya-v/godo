-- Reverses 000010: restore the stock.warehouse list arch and remove the search
-- view 000010 / the module view XML added.
DELETE FROM ir_model_data
WHERE model = 'ir.ui.view'
  AND res_id IN (
      SELECT id FROM ir_ui_view
      WHERE model = 'stock.warehouse'
        AND type = 'search'
        AND name = 'stock.warehouse.search'
  );

DELETE FROM ir_ui_view
WHERE model = 'stock.warehouse'
  AND type = 'search'
  AND name = 'stock.warehouse.search';

UPDATE ir_ui_view
SET arch = '<list string="Warehouses">
    <field name="name"/>
    <field name="code"/>
    <field name="company_id"/>
    <field name="active"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.warehouse' AND type = 'list' AND name = 'stock.warehouse.list';
