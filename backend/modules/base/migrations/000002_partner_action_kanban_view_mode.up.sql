-- VIEW-003: the pinned Odoo 18 reference contacts action (contacts.action_contacts)
-- advertises kanban first. Core migration 000052 provides the Partners Kanban
-- arch. The XML reload also writes this on upgrade; this migration keeps an
-- existing database correct if the asset reload is skipped. It is idempotent
-- and resolves the action through its xmlid.
UPDATE ir_actions_act_window
SET view_mode = 'kanban,list,form'
WHERE id = (
    SELECT res_id FROM ir_model_data
    WHERE module = 'base'
      AND name = 'action_partners'
      AND model = 'ir.actions.act_window'
);
