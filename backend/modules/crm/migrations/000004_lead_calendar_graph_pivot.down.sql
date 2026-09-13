-- Reverses 000004: drop the calendar, pivot and graph modes from the CRM
-- Pipeline window action.
UPDATE ir_actions_act_window
SET view_mode = 'kanban,list,form'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'crm'
      AND name = 'crm_lead_action_pipeline'
      AND model = 'ir.actions.act_window'
);
