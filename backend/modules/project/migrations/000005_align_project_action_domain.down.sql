-- Revert the ACT-001 Projects action domain alignment.
UPDATE ir_actions_act_window
SET domain = '[["active", "=", true]]'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'project'
      AND name = 'action_projects'
      AND model = 'ir.actions.act_window'
);
