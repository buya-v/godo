-- ORM-007b follow-up: migration 000004 registers res.partner.industry_id as a
-- many2one, so VIEW-001 requires the served res.partner form arch to name it.
--
-- The pinned Odoo 18 reference's res.partner form shows industry_id and the
-- differential fixture (view_arch_differential_test.go) fails any field the
-- reference shows that godo registers but its arch omits. godo's form arch comes
-- from migration 000054, which does not know industry_id, so this adds the field
-- to the same Contact Information group where vat and company_registry live.
--
-- Targets the row 000041/000051/000054 maintain by name, so a different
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
                <field name="industry_id"/>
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
