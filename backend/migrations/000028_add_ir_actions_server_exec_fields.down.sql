-- Rollback server action execution fields.
DROP INDEX IF EXISTS idx_ir_actions_server_crud_model;

ALTER TABLE ir_actions_server
    DROP COLUMN IF EXISTS crud_model_id,
    DROP COLUMN IF EXISTS value,
    DROP COLUMN IF EXISTS child_ids;
