-- Remove groups_ids column from ir_ui_menu
DROP INDEX IF EXISTS idx_ir_ui_menu_groups;
ALTER TABLE ir_ui_menu DROP COLUMN IF EXISTS groups_ids;

