-- Reverses 000009: drop the kanban and calendar modes from the Transfers
-- window action.
UPDATE ir_actions_act_window
SET view_mode = 'list,form'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'inventory'
      AND name = 'action_picking_tree_all'
      AND model = 'ir.actions.act_window'
);
