-- Revert the ACT-001 Partners action context seed.
UPDATE ir_actions_act_window
SET context = '{}'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'base'
      AND name = 'action_partners'
      AND model = 'ir.actions.act_window'
);
