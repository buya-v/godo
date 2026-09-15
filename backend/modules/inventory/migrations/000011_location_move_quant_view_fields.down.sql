-- Reverses 000011: restore the stock.location, stock.move and stock.quant list
-- arches that showed their godo-only columns by default.
UPDATE ir_ui_view
SET arch = '<list string="Locations">
    <field name="complete_name"/>
    <field name="usage"/>
    <field name="company_id"/>
    <field name="active"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.location' AND type = 'list' AND name = 'stock.location.list';

UPDATE ir_ui_view
SET arch = '<list string="Stock Moves">
    <field name="date"/>
    <field name="reference"/>
    <field name="product_id"/>
    <field name="location_id"/>
    <field name="location_dest_id"/>
    <field name="product_uom_qty"/>
    <field name="quantity"/>
    <field name="state"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.move' AND type = 'list' AND name = 'stock.move.list';

UPDATE ir_ui_view
SET arch = '<list string="Inventory">
    <field name="product_id"/>
    <field name="location_id"/>
    <field name="quantity"/>
    <field name="reserved_quantity"/>
    <field name="company_id"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.quant' AND type = 'list' AND name = 'stock.quant.list';
