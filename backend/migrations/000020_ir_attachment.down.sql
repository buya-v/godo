-- Drop attachment table
DROP INDEX IF EXISTS idx_ir_attachment_active;
DROP INDEX IF EXISTS idx_ir_attachment_access_token;
DROP INDEX IF EXISTS idx_ir_attachment_checksum;
DROP INDEX IF EXISTS idx_ir_attachment_res_field;
DROP INDEX IF EXISTS idx_ir_attachment_res;
DROP TABLE IF EXISTS ir_attachment;
