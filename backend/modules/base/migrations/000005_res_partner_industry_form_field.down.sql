-- Reverses 000005: restore the res.partner form arch migration 000054 set,
-- without the industry_id field this migration added.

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
