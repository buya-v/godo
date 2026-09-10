-- Revert ir.ui.menu.groups_id back to godo's pre-Odoo-18 groups_ids name.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'ir_ui_menu' AND column_name = 'groups_id'
    ) THEN
        IF NOT EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_name = 'ir_ui_menu' AND column_name = 'groups_ids'
        ) THEN
            ALTER TABLE ir_ui_menu RENAME COLUMN groups_id TO groups_ids;
        END IF;
    END IF;
END $$;

ALTER INDEX IF EXISTS idx_ir_ui_menu_groups_id RENAME TO idx_ir_ui_menu_groups;
