-- VIEW-001 slice 4: crm.lost.reason's served list arch must show the pinned
-- Odoo 18 reference's default-visible columns.
--
-- The differential fixture (view_arch_account_tag_lost_reason_stage_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. The reference's crm.lost.reason list shows
-- only name by default; godo additionally showed its active extension. It is
-- optional-hidden here so the default columns match the reference while the
-- field stays available.
--
-- The reference also has a form and a search view for crm.lost.reason; godo has
-- neither, and the fixture records that absence rather than creating them. The
-- list row is seeded by this module, so it is updated by its exact seeded name
-- and the module view XML is updated alongside this migration for fresh
-- installs.

UPDATE ir_ui_view
SET arch = '<list string="Lost Reasons">
    <field name="name"/>
    <field name="active" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'crm.lost.reason' AND type = 'list' AND name = 'crm.lost.reason.list';
