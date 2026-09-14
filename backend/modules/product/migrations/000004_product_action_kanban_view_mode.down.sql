-- Revert VIEW-003 Products window action view_mode.
UPDATE ir_actions_act_window
SET view_mode = 'list,form'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'product'
      AND name = 'action_products'
      AND model = 'ir.actions.act_window'
);
