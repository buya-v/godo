-- ORM-007 follow-up: migration 000053 gave res.partner the two fields
-- _get_complete_name reads (type, company_name), so the served form arch must
-- name them the way the pinned Odoo 18 reference does. VIEW-001 requires every
-- field the reference form shows that godo registers to appear in godo's arch;
-- leaving them out made a registered field dangling and failed the res.partner
-- form differential. The reference's own form layout is heavily conditional
-- (company_name invisible unless set, type readonly when user_ids is set), and
-- godo's simplified arch does not model those attributes, so this adds the two
-- fields as plain visible fields in the Contact Information group.
--
-- Targets the row migrations 000041/000051 maintain by name, so a different
-- res.partner form another module or user added is left alone.

UPDATE ir_ui_view
SET arch = '<form string="Partner">
    <sheet>
        <group>
            <group string="Contact Information">
                <field name="name"/>
                <field name="is_company"/>
                <field name="company_name"/>
                <field name="type"/>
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
