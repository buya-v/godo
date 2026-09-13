-- Revert 000051: drop the _rec_names_search columns from the served
-- res.partner arches, back to the arches 000041 (form) and 000045 (list) set.

UPDATE ir_ui_view
SET arch = '<list>
    <field name="display_name"/>
    <field name="phone" optional="show"/>
    <field name="email" optional="show"/>
    <field name="city" optional="show"/>
    <field name="company_id" optional="show"/>
    <field name="name" optional="hide"/>
    <field name="country" optional="hide"/>
    <field name="is_company" optional="hide"/>
    <field name="active" optional="hide"/>
    <field name="create_date" optional="hide"/>
    <field name="write_date" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List';

UPDATE ir_ui_view
SET arch = '<form string="Partner">
    <sheet>
        <group>
            <group string="Contact Information">
                <field name="name"/>
                <field name="is_company"/>
                <field name="email"/>
                <field name="phone"/>
                <field name="website"/>
            </group>
            <group string="Address">
                <field name="city"/>
                <field name="company_id"/>
                <field name="parent_id"/>
            </group>
        </group>
        <group>
            <field name="active"/>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'form' AND name = 'Partners Form';
