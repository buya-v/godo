-- APP-PROJ-001d: project.task assignees are a many2many in the pinned Odoo 18
-- reference (field user_ids, string 'Assignees', store=true), not the many2one
-- project.task.user_id godo used to declare.
--
-- The reference's link table project_task_user_rel carries extra columns
-- (stage_id, create_uid, ...) because Odoo SHARES it with per-user personal
-- stages (project.task.personal_stage_type_ids). Personal stages are out of
-- scope for this migration; only the task<->user link is created here, with
-- the ondelete semantics the reference uses for that foreign key.
CREATE TABLE IF NOT EXISTS project_task_user_rel (
    task_id INTEGER NOT NULL REFERENCES project_task(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES res_users(id) ON DELETE CASCADE,
    PRIMARY KEY (task_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_project_task_user_rel_user ON project_task_user_rel(user_id);

-- Preserve any existing single-assignee value rather than dropping it: godo
-- currently has none, but a non-null user_id must move into the join table.
-- The column is absent on a fresh install (the registry no longer declares
-- it), so the copy is skipped when information_schema does not list it.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_task' AND column_name = 'user_id'
    ) THEN
        INSERT INTO project_task_user_rel (task_id, user_id)
        SELECT id, user_id FROM project_task WHERE user_id IS NOT NULL
        ON CONFLICT DO NOTHING;
    END IF;
END $$;

ALTER TABLE project_task DROP COLUMN IF EXISTS user_id;

-- The reference's task list/search views expose user_ids. The list arch is
-- written by core migration 000045, the search arch by core migration 000044
-- (the module XML is reloaded separately on upgrade), so rewrite both stored
-- arches to name the new field for parity (VIEW-001).
UPDATE ir_ui_view
SET arch = '<list string="Tasks">
    <field name="sequence" widget="handle" optional="hide"/>
    <field name="priority"/>
    <field name="state"/>
    <field name="name"/>
    <field name="project_id"/>
    <field name="partner_id" optional="hide"/>
    <field name="user_ids" optional="show"/>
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
    <field name="user_ids"/>
</search>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.task' AND type = 'search' AND name = 'project.task.search';

-- The followers-only task rules (migration 000009) were written against the
-- old many2one column. Point them at the many2many field the way the
-- reference's own rules do: ('user_ids', 'in', user.id).
UPDATE ir_rule
SET domain_force = replace(domain_force, '["user_id", "=", "user.id"]', '["user_ids", "in", ["user.id"]]'),
    write_date = CURRENT_TIMESTAMP
WHERE model_id = (SELECT id FROM ir_model WHERE model = 'project.task')
  AND domain_force LIKE '%["user_id", "=", "user.id"]%';
