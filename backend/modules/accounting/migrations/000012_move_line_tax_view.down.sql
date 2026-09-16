-- Reverses 000012: restore the account.move.line list and form arches without
-- tax_ids (the arches 000009 left behind).
UPDATE ir_ui_view
SET arch = '<list string="Journal Items">
    <field name="date"/>
    <field name="move_id" optional="hide"/>
    <field name="account_id" optional="hide"/>
    <field name="partner_id"/>
    <field name="name"/>
    <field name="product_id" optional="hide"/>
    <field name="debit"/>
    <field name="credit"/>
    <field name="balance" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move.line' AND type = 'list' AND name = 'account.move.line.list';

UPDATE ir_ui_view
SET arch = '<form string="Journal Item">
    <sheet>
        <group>
            <group>
                <field name="move_id"/>
                <field name="account_id"/>
                <field name="partner_id"/>
                <field name="product_id"/>
            </group>
            <group>
                <field name="name"/>
                <field name="date"/>
                <field name="company_id"/>
            </group>
        </group>
        <group>
            <group>
                <field name="debit"/>
                <field name="credit"/>
            </group>
            <group>
                <field name="balance"/>
                <field name="quantity"/>
            </group>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move.line' AND type = 'form' AND name = 'account.move.line.form';
