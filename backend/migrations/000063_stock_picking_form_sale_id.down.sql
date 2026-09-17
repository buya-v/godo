-- Revert 000063: restore 000044's stock.picking form arch, without sale_id.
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
