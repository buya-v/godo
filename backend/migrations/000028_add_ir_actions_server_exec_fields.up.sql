-- Server action object_create/object_write/multi execution fields.
-- Mirrors the Odoo ir.actions.server columns that describe what a server
-- action mutates when it runs: crud_model_id (target model), value (JSON
-- payload of values to create/write), and child_ids (multi-action children).
ALTER TABLE ir_actions_server
    ADD COLUMN IF NOT EXISTS crud_model_id INTEGER,
    ADD COLUMN IF NOT EXISTS value TEXT,
    ADD COLUMN IF NOT EXISTS child_ids TEXT;

CREATE INDEX IF NOT EXISTS idx_ir_actions_server_crud_model
    ON ir_actions_server(crud_model_id);
