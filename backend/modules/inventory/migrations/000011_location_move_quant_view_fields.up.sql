-- VIEW-001 slice 5: stock.location's, stock.move's and stock.quant's served
-- list arches must show the pinned Odoo 18 reference's default-visible columns
-- in the same order.
--
-- The differential fixture (view_arch_move_line_location_move_quant_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. The reference's stock.location list
-- registers only complete_name/usage (company_id is statically hidden and active
-- is a registered-hidden search field), so godo's company_id/active columns are
-- optional-hidden. The reference's stock.move list shows
-- product_id/product_uom_qty/state by default and hides
-- company_id/date/location_id/location_dest_id/picking_id, so godo's
-- date/reference/location_id/location_dest_id/quantity columns are
-- optional-hidden. The reference's stock.quant list shows
-- location_id/product_id/reserved_quantity in that order, so godo's product_id
-- moves after location_id and its quantity/company_id columns are
-- optional-hidden.
--
-- Only the gaps are closed. Fields the reference declares that godo does not
-- register (stock.location is_empty/comment/last_inventory_date/...;
-- stock.move date_deadline/origin/sequence/product_uom_category_id;
-- stock.quant available_quantity/cost_method/tracking/value/...) are
-- deliberately not invented, and the reference's conditional columns are not
-- replicated (godo does not evaluate column visibility expressions). The list
-- rows are seeded by this module, so they are updated by their exact seeded
-- names and the module view XML is updated alongside this migration for fresh
-- installs.

UPDATE ir_ui_view
SET arch = '<list string="Locations">
    <field name="complete_name"/>
    <field name="usage"/>
    <field name="company_id" optional="hide"/>
    <field name="active" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.location' AND type = 'list' AND name = 'stock.location.list';

UPDATE ir_ui_view
SET arch = '<list string="Stock Moves">
    <field name="date" optional="hide"/>
    <field name="reference" optional="hide"/>
    <field name="product_id"/>
    <field name="location_id" optional="hide"/>
    <field name="location_dest_id" optional="hide"/>
    <field name="product_uom_qty"/>
    <field name="quantity" optional="hide"/>
    <field name="state"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.move' AND type = 'list' AND name = 'stock.move.list';

UPDATE ir_ui_view
SET arch = '<list string="Inventory">
    <field name="location_id"/>
    <field name="product_id"/>
    <field name="quantity" optional="hide"/>
    <field name="reserved_quantity"/>
    <field name="company_id" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.quant' AND type = 'list' AND name = 'stock.quant.list';
