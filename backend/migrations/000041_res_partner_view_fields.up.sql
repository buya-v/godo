-- VIEW-001: res.partner's served arches must show every registered field the
-- pinned Odoo 18 reference view also shows.
--
-- The base module's data/views.xml is not listed in its manifest, so it is never
-- installed; the rows migration 000016 seeded are what /api/v1/views actually
-- serves. Two registered fields the reference list shows -- display_name and
-- company_id -- were missing from the list arch, res.partner had no form arch a
-- generic form could use, and /search returned 404.
--
-- Only gaps are filled here. Fields the reference shows that godo does not
-- register at all (mobile, vat, category_id, user_id, ...), the REF-001
-- generation renames/type changes (country -> country_id, street vs address),
-- and values godo has no table/column for are deliberately not invented.
-- Inserted under an explicit name so test-inheritance leftovers on a dev
-- database do not suppress the form row.
-- The list update targets the row migration 000016 seeded by name, so a list
-- view another module or a user added for res.partner is left alone.

UPDATE ir_ui_view
SET arch = '<list>
    <field name="name"/>
    <field name="display_name"/>
    <field name="email" optional="show"/>
    <field name="phone" optional="show"/>
    <field name="city" optional="show"/>
    <field name="country" optional="hide"/>
    <field name="company_id" optional="show"/>
    <field name="is_company" optional="show"/>
    <field name="active" optional="hide"/>
    <field name="create_date" optional="hide"/>
    <field name="write_date" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List';

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'res.partner', 'form', 'Partners Form',
'<form string="Partner">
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
</form>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'res.partner' AND type = 'form' AND name = 'Partners Form'
);

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'res.partner', 'search', 'Partners Search',
'<search string="Partners">
    <field name="name"/>
    <field name="parent_id"/>
    <field name="email"/>
    <field name="phone"/>
</search>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'res.partner' AND type = 'search' AND name = 'Partners Search'
);
