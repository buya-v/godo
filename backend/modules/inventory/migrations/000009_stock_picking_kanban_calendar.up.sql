-- VIEW-003: the pinned Odoo 18 reference (stock.action_picking_tree_all)
-- exposes list,kanban,form,calendar; godo's views.xml now defines
-- stock.picking kanban and calendar arches, so the Transfers window action is
-- extended to reach them.
--
-- The XML reload writes this on upgrade; this migration keeps an existing
-- database correct if the asset reload is skipped. It is idempotent and
-- resolves the action through its xmlid.
UPDATE ir_actions_act_window
SET view_mode = 'list,kanban,form,calendar'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'inventory'
      AND name = 'action_picking_tree_all'
      AND model = 'ir.actions.act_window'
);
