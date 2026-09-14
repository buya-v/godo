-- Reverses 000006: drop the pivot and graph modes from the Tasks window
-- action.
UPDATE ir_actions_act_window
SET view_mode = 'kanban,list,form,calendar,gantt'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'project'
      AND name = 'action_tasks'
      AND model = 'ir.actions.act_window'
);
