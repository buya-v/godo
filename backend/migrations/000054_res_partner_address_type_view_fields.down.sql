-- Revert 000054: drop type/company_name from the served res.partner form,
-- back to the arch 000051 set.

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
