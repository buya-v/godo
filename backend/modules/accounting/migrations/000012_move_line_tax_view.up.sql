-- ACC-TAX-001: the account.move.line views must serve tax_ids now that the
-- model registers it.
--
-- The VIEW-001 differential compares the reference's declared field set with
-- godo's served set. The reference declares tax_ids on both the list (with
-- optional="hide") and the form, and once godo registers the field the gap
-- assertion requires godo's arch to name it. The module view XML is updated
-- alongside this migration for fresh installs; the list and form rows are
-- seeded by this module, so they are updated here by their exact seeded names.

UPDATE ir_ui_view
SET arch = '<list string="Journal Items">
    <field name="date"/>
    <field name="move_id" optional="hide"/>
    <field name="account_id" optional="hide"/>
    <field name="partner_id"/>
    <field name="name"/>
    <field name="product_id" optional="hide"/>
    <field name="tax_ids" optional="hide"/>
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
        <group string="Taxes">
            <field name="tax_ids"/>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move.line' AND type = 'form' AND name = 'account.move.line.form';
