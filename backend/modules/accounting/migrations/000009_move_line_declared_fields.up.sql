-- VIEW-001 slice 5 (continued): the reference's account.move.line declarations
-- godo registers must be served, not only the default columns fixed in 000008.
--
-- The differential fixture compares the reference's declared field set against
-- godo's served set. The reference list declares product_id optional="hide"
-- (registered on godo) and its form declares product_id and quantity (both
-- registered on godo). 000008 optional-hid godo's moved default columns; this
-- migration adds product_id to the list and product_id/quantity to the form so
-- the declared sets agree, without inventing fields godo does not register.
--
-- The list and form rows are seeded by this module, so they are updated by
-- their exact seeded name and the module view XML is updated alongside this
-- migration for fresh installs.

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
