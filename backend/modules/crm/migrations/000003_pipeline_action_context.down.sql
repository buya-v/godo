-- Revert the ACT-001 CRM Pipeline action context seed.
UPDATE ir_actions_act_window
SET context = '{}'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'crm'
      AND name = 'crm_lead_action_pipeline'
      AND model = 'ir.actions.act_window'
);
