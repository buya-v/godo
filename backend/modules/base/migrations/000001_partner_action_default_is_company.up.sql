-- ACT-001: seed the Partners window action context with the pinned Odoo 18
-- reference (contacts.action_contacts), whose context is
-- {'default_is_company': True}. res.partner.is_company is a registered godo
-- field, so the default is honoured.
--
-- The XML reload also writes this value on upgrade; this migration keeps an
-- existing database correct if the asset reload is skipped for any reason.
-- It is idempotent and resolves the action through its xmlid so it works
-- whatever physical id the row has.
UPDATE ir_actions_act_window
SET context = '{''default_is_company'': True}'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'base'
      AND name = 'action_partners'
      AND model = 'ir.actions.act_window'
);
