-- ACT-001: align the Projects window action's domain with the pinned Odoo 18
-- reference (project.open_view_project_all), whose domain is empty.
--
-- godo had spelled the domain [["active", "=", true]]. project.project is
-- archivable and the ORM applies Odoo's implicit active_test, so an empty
-- domain already hides archived projects; making the domain empty matches the
-- reference's action definition without changing the visible list.
--
-- The XML reload also writes this value on upgrade; this migration keeps an
-- existing database correct if the asset reload is skipped for any reason. It
-- is idempotent and resolves the action through its xmlid so it works whatever
-- physical id the row has.
UPDATE ir_actions_act_window
SET domain = '[]'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'project'
      AND name = 'action_projects'
      AND model = 'ir.actions.act_window'
);
