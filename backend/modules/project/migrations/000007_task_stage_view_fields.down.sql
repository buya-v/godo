-- Reverses 000007: restore the project.task.stage list arch that showed
-- project_id by default.
UPDATE ir_ui_view
SET arch = '<list string="Task Stages">
    <field name="sequence" widget="handle"/>
    <field name="name"/>
    <field name="fold"/>
    <field name="project_id"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.task.stage' AND type = 'list' AND name = 'project.task.stage.list';
