-- Revert VIEW-003 Partners window action view_mode.
UPDATE ir_actions_act_window
SET view_mode = 'list,form'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'base'
      AND name = 'action_partners'
      AND model = 'ir.actions.act_window'
);
