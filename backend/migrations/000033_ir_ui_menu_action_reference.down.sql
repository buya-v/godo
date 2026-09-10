-- Split ir.ui.menu.action back into godo's action_id + action_type pair.
-- action_type is restored in the short form ('window'/'server'/'url'), which
-- is the one loadMenuAction resolved; the full-model-name variant was dead.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'ir_ui_menu' AND column_name = 'action'
    ) THEN
        ALTER TABLE ir_ui_menu ADD COLUMN IF NOT EXISTS action_id INTEGER;
        ALTER TABLE ir_ui_menu ADD COLUMN IF NOT EXISTS action_type VARCHAR(50);

        UPDATE ir_ui_menu
        SET action_id = split_part(action, ',', 2)::INTEGER,
            action_type = CASE split_part(action, ',', 1)
                WHEN 'ir.actions.act_window' THEN 'window'
                WHEN 'ir.actions.server' THEN 'server'
                WHEN 'ir.actions.url' THEN 'url'
                ELSE NULL
            END
        WHERE action IS NOT NULL AND action <> '';

        DROP INDEX IF EXISTS idx_ir_ui_menu_action;
        ALTER TABLE ir_ui_menu DROP COLUMN action;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_ir_ui_menu_action ON ir_ui_menu(action_id, action_type);

UPDATE ir_ui_view
SET arch = replace(arch, '<field name="action" optional="show"/>', '<field name="action_id" optional="show"/>')
WHERE model = 'ir.ui.menu'
  AND type = 'list'
  AND arch LIKE '%<field name="action" optional="show"/>%';
