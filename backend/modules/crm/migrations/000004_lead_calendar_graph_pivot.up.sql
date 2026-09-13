-- VIEW-003: the pinned Odoo 18 reference (crm.crm_lead_action_pipeline)
-- exposes kanban,list,graph,pivot,form,calendar,activity; godo's views.xml now
-- defines crm.lead calendar, graph and pivot arches, so the pipeline window
-- action is extended to reach them.
--
-- The XML reload writes this on upgrade; this migration keeps an existing
-- database correct if the asset reload is skipped. It is idempotent and
-- resolves the action through its xmlid.
UPDATE ir_actions_act_window
SET view_mode = 'kanban,list,form,calendar,pivot,graph'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'crm'
      AND name = 'crm_lead_action_pipeline'
      AND model = 'ir.actions.act_window'
);
