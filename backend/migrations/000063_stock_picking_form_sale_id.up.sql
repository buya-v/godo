-- APP-ACC-001k: stock.picking.sale_id is a real link to the sale.order that
-- launched the transfer. The column is added by the inventory module migration
-- 000013, but the form view is owned by 000044 and would not render a field it
-- never declared, so surface it here exactly as the module view XML does for
-- the fields it owns. sale_id sits with the other transfer-information fields,
-- next to origin, which keeps carrying the order name as a char.
UPDATE ir_ui_view
SET arch = '<form string="Transfer">
    <header>
        <field name="state" widget="statusbar" statusbar_visible="draft,assigned,confirmed,done"/>
    </header>
    <sheet>
        <group>
            <group string="Transfer Information">
                <field name="name"/>
                <field name="origin"/>
                <field name="sale_id"/>
                <field name="partner_id"/>
                <field name="picking_type_id"/>
            </group>
            <group string="Schedule">
                <field name="backorder_id"/>
                <field name="scheduled_date"/>
                <field name="date_deadline"/>
                <field name="date_done"/>
                <field name="priority"/>
                <field name="user_id"/>
            </group>
        </group>
        <group string="Notes">
            <field name="note"/>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.picking' AND type = 'form' AND name = 'stock.picking.form';
