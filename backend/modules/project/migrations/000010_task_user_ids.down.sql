-- Reverse APP-PROJ-001d: restore project.task.user_id as a many2one, folding
-- the many2many links back into the single column (the first linked user wins;
-- the reference-style command list can hold several, the old column cannot).
ALTER TABLE project_task ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL;

UPDATE project_task t
SET user_id = link.user_id
FROM (
    SELECT DISTINCT ON (task_id) task_id, user_id
    FROM project_task_user_rel
    ORDER BY task_id, user_id
) AS link
WHERE t.id = link.task_id AND t.user_id IS NULL;

UPDATE ir_rule
SET domain_force = replace(domain_force, '["user_ids", "in", ["user.id"]]', '["user_id", "=", "user.id"]'),
    write_date = CURRENT_TIMESTAMP
WHERE model_id = (SELECT id FROM ir_model WHERE model = 'project.task')
  AND domain_force LIKE '%["user_ids", "in", ["user.id"]]%';

UPDATE ir_ui_view
SET arch = '<list string="Tasks">
    <field name="sequence" widget="handle" optional="hide"/>
    <field name="priority"/>
    <field name="state"/>
    <field name="name"/>
    <field name="project_id"/>
    <field name="partner_id" optional="hide"/>
    <field name="user_id" optional="show"/>
    <field name="stage_id" optional="show"/>
    <field name="date_deadline" optional="hide"/>
    <field name="allocated_hours" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.task' AND type = 'list' AND name = 'project.task.list';

UPDATE ir_ui_view
SET arch = '<search string="Tasks">
    <field name="name"/>
    <field name="stage_id"/>
    <field name="project_id"/>
    <field name="partner_id"/>
</search>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.task' AND type = 'search' AND name = 'project.task.search';

DROP TABLE IF EXISTS project_task_user_rel;
