-- VIEW-003: the pinned Odoo 18 reference (project.action_view_all_task)
-- exposes list,kanban,form,calendar,pivot,graph,activity; godo's views.xml now
-- defines project.task graph and pivot arches, so the Tasks window action is
-- extended to reach them. activity needs the absent mail module and stays a
-- recorded divergence.
--
-- The XML reload writes this on upgrade; this migration keeps an existing
-- database correct if the asset reload is skipped. It is idempotent and
-- resolves the action through its xmlid.
UPDATE ir_actions_act_window
SET view_mode = 'kanban,list,form,calendar,gantt,pivot,graph'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'project'
      AND name = 'action_tasks'
      AND model = 'ir.actions.act_window'
);
