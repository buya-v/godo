-- ORM-006 follow-up: res.partner now registers the _rec_names_search columns
-- (stored complete_name, ref, vat, company_registry -- see migration 000050),
-- so the served views must name them the way the pinned Odoo 18 reference
-- does. Every field the reference view shows that godo registers has to appear
-- in godo's arch (VIEW-001); leaving these out made a registered field
-- dangling and failed the res.partner differential.
--
-- The reference list marks complete_name column_invisible="True" and vat
-- optional="hide". godo's view parser has no column_invisible, so both are
-- recorded as optional="hide": either way they are hidden by default, which is
-- what the list's default-visible column comparison checks. The form
-- company_registry/ref/vat are plain visible fields in the reference.
--
-- Targets the rows migrations 000016/000041/000045 maintain by name, so a
-- different res.partner list/form another module or user added is left alone.

UPDATE ir_ui_view
SET arch = '<list>
    <field name="complete_name" optional="hide"/>
    <field name="display_name"/>
    <field name="phone" optional="show"/>
    <field name="email" optional="show"/>
    <field name="city" optional="show"/>
    <field name="company_id" optional="show"/>
    <field name="name" optional="hide"/>
    <field name="country" optional="hide"/>
    <field name="vat" optional="hide"/>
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
                <field name="ref"/>
                <field name="vat"/>
                <field name="company_registry"/>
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
