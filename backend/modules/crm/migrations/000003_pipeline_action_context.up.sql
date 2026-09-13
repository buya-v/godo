-- ACT-001: seed the CRM Pipeline window action context default_type from the
-- pinned Odoo 18 reference (crm.crm_lead_action_pipeline), which opens
-- crm.lead pre-set to opportunities. crm.lead.type is a registered godo field
-- so the default is honoured.
--
-- The reference context also carries search_default_assigned_to_me, but that
-- names a search-view filter godo does not model, so it is deliberately not
-- seeded here (see modules/crm/data/views.xml).
--
-- The XML reload also writes this value on upgrade; this migration keeps an
-- existing database correct if the asset reload is skipped. It is idempotent
-- and resolves the action through its xmlid.
UPDATE ir_actions_act_window
SET context = '{''default_type'': ''opportunity''}'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'crm'
      AND name = 'crm_lead_action_pipeline'
      AND model = 'ir.actions.act_window'
);
