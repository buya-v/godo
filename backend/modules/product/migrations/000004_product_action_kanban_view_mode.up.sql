-- VIEW-003: the pinned Odoo 18 reference products action advertises kanban
-- first. Core migration 000052 provides the Products Kanban arch (the product
-- module's data/views.xml is not in its manifest, so product.product views live
-- in core migrations). The XML reload also writes this on upgrade; this
-- migration keeps an existing database correct if the asset reload is skipped.
-- It is idempotent and resolves the action through its xmlid.
UPDATE ir_actions_act_window
SET view_mode = 'kanban,list,form'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'product'
      AND name = 'action_products'
      AND model = 'ir.actions.act_window'
);
