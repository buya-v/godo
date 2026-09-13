-- VIEW-003: the pinned Odoo 18 reference (sale.action_orders and
-- sale.action_quotations_with_onboarding) exposes list,kanban,form,calendar,
-- pivot,graph,activity; godo's views.xml now defines sale.order calendar,
-- graph and pivot arches, so both window actions are extended to reach them.
--
-- The XML reload writes this on upgrade; this migration keeps an existing
-- database correct if the asset reload is skipped. It is idempotent and
-- resolves each action through its xmlid.
UPDATE ir_actions_act_window
SET view_mode = 'list,form,kanban,calendar,pivot,graph'
WHERE id IN (
    SELECT res_id FROM ir_model_data
    WHERE module = 'sales'
      AND name IN ('action_sale_orders', 'action_quotations')
      AND model = 'ir.actions.act_window'
);
