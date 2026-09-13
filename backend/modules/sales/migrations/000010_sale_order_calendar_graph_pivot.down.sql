-- Reverses 000010: drop the calendar, pivot and graph modes from the sales
-- orders and quotations window actions.
UPDATE ir_actions_act_window
SET view_mode = 'list,form,kanban'
WHERE id IN (
    SELECT res_id FROM ir_model_data
    WHERE module = 'sales'
      AND name IN ('action_sale_orders', 'action_quotations')
      AND model = 'ir.actions.act_window'
);
