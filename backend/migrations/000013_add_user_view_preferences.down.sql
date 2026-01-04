-- Rollback user view customization table

DROP TRIGGER IF EXISTS trigger_ir_ui_view_custom_updated_at ON ir_ui_view_custom;
DROP FUNCTION IF EXISTS update_ir_ui_view_custom_updated_at();
DROP TABLE IF EXISTS ir_ui_view_custom;
