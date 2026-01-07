-- Drop recent records table and related objects
DROP TRIGGER IF EXISTS trigger_update_ir_recent_write_date ON ir_recent;
DROP FUNCTION IF EXISTS update_ir_recent_write_date();
DROP TABLE IF EXISTS ir_recent;
