-- Odoo 18 replaces godo's ir.ui.menu.action_id + action_type pair with a
-- single `action` reference field holding '<model>,<id>' (e.g.
-- 'ir.actions.act_window,70').
--
-- godo carried two conventions for action_type simultaneously: 'window' /
-- 'server' / 'url' (which loadMenuAction understood) and the full model name
-- 'ir.actions.act_window' (which it did not, falling through to `default:
-- return`). Both are folded into the single reference form here. Rows whose
-- action_id is NULL get a NULL action, which is what a container menu should
-- have; that is the honest representation, so no action is invented for them.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'ir_ui_menu' AND column_name = 'action'
    ) THEN
        ALTER TABLE ir_ui_menu ADD COLUMN action VARCHAR(255);
    END IF;

    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'ir_ui_menu' AND column_name = 'action_id'
    ) THEN
        UPDATE ir_ui_menu
        SET action = CASE
            WHEN action_type IN ('window', 'ir.actions.act_window')
                THEN 'ir.actions.act_window,' || action_id
            WHEN action_type IN ('server', 'ir.actions.server')
                THEN 'ir.actions.server,' || action_id
            WHEN action_type IN ('url', 'ir.actions.url')
                THEN 'ir.actions.url,' || action_id
            ELSE NULL
        END
        WHERE action_id IS NOT NULL AND action IS NULL;

        DROP INDEX IF EXISTS idx_ir_ui_menu_action;
        ALTER TABLE ir_ui_menu DROP COLUMN action_id;
        ALTER TABLE ir_ui_menu DROP COLUMN IF EXISTS action_type;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_ir_ui_menu_action ON ir_ui_menu(action);

-- The seeded ir.ui.menu list view (migration 000016) offers action_id as an
-- optional column. That field no longer exists, so the column is retargeted
-- at the reference field rather than left pointing at nothing.
UPDATE ir_ui_view
SET arch = replace(arch, '<field name="action_id" optional="show"/>', '<field name="action" optional="show"/>')
WHERE model = 'ir.ui.menu'
  AND type = 'list'
  AND arch LIKE '%<field name="action_id" optional="show"/>%';
