-- VIEW-001 slice 4: project.task.stage's served list arch must show the pinned
-- Odoo 18 reference's default-visible columns.
--
-- The differential fixture (view_arch_account_tag_lost_reason_stage_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. project.task.stage is a REF-001 generation
-- rename of the reference's project.task.type, whose list shows
-- sequence/name/fold by default; godo additionally showed its project_id
-- extension. It is optional-hidden here so the default columns match the
-- reference while the field stays available.
--
-- The reference also has a search view for project.task.type; godo has none for
-- project.task.stage, and the fixture records that absence rather than creating
-- one. The list row is seeded by this module, so it is updated by its exact
-- seeded name and the module view XML is updated alongside this migration for
-- fresh installs.

UPDATE ir_ui_view
SET arch = '<list string="Task Stages">
    <field name="sequence" widget="handle"/>
    <field name="name"/>
    <field name="fold"/>
    <field name="project_id" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.task.stage' AND type = 'list' AND name = 'project.task.stage.list';
