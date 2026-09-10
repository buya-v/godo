-- Odoo 18 names the menu access field ir.ui.menu.groups_id (singular).
-- godo stores it as an INTEGER[] column rather than a m2m table, so the
-- rename is a plain column rename plus its GIN index.
--
-- The guards are nested rather than ANDed: PL/pgSQL plans an entire IF
-- expression as one query, so `IF EXISTS(col_a) AND <references col_a>`
-- fails to parse once col_a is gone. Nesting keeps this re-runnable.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'ir_ui_menu' AND column_name = 'groups_ids'
    ) THEN
        IF NOT EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_name = 'ir_ui_menu' AND column_name = 'groups_id'
        ) THEN
            ALTER TABLE ir_ui_menu RENAME COLUMN groups_ids TO groups_id;
        END IF;
    END IF;
END $$;

ALTER INDEX IF EXISTS idx_ir_ui_menu_groups RENAME TO idx_ir_ui_menu_groups_id;
