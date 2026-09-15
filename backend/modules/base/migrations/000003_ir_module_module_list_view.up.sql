-- VIEW-001 slice 6: ir.module.module's served list arch must show the pinned
-- Odoo 18 reference's default-visible columns.
--
-- The differential fixture (view_arch_ir_module_module_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. The reference's ir.module.module list shows
-- shortdesc/author/website/installed_version/state by default and declares
-- module_type and name column_invisible. godo served no ir.module.module view at
-- all, so this seeds the list row that base/data/views.xml declares; base's
-- views.xml is not part of the module manifest data, so the served row is
-- created by this migration. name is optional-hidden so it stays available
-- without being a default column; module_type is not registered by godo and is
-- not invented.
--
-- The reference's form declares shortdesc/author/website only conditionally
-- (invisible="<expression>"), so no form is served: those conditional fields
-- are recorded by the differential fixture, not added. godo serves no search
-- view of this model either, and that absence is recorded rather than filled.

INSERT INTO ir_ui_view (name, model, type, arch, priority)
SELECT 'ir.module.module.list', 'ir.module.module', 'list', '<list string="Apps">
    <field name="shortdesc"/>
    <field name="author"/>
    <field name="website"/>
    <field name="installed_version"/>
    <field name="name" optional="hide"/>
    <field name="state" widget="badge"/>
</list>', 10
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view WHERE model = 'ir.module.module' AND type = 'list'
);

UPDATE ir_ui_view
SET arch = '<list string="Apps">
    <field name="shortdesc"/>
    <field name="author"/>
    <field name="website"/>
    <field name="installed_version"/>
    <field name="name" optional="hide"/>
    <field name="state" widget="badge"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'ir.module.module' AND type = 'list' AND name = 'ir.module.module.list';
