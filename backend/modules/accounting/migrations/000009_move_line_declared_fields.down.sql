-- Reverses 000009: drop product_id from the list arch and product_id/quantity
-- from the form arch, restoring what 000008 left.
UPDATE ir_ui_view
SET arch = '<list string="Journal Items">
    <field name="date"/>
    <field name="move_id" optional="hide"/>
    <field name="account_id" optional="hide"/>
    <field name="partner_id"/>
    <field name="name"/>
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
            </group>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move.line' AND type = 'form' AND name = 'account.move.line.form';
