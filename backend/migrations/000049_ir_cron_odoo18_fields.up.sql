-- Odoo 18 ir.cron field surface: the reference keeps failure bookkeeping on
-- the cron row (failure_count, first_failure_date) and makes the row a thin
-- schedule around a linked ir.actions.server (ir_actions_server_id). godo
-- already stores its own execution fields directly on ir_cron, so this
-- migration only adds the three fields that carry the reference's observable
-- state. It does not remove godo's own columns (numbercall, doall,
-- cron_expression, model_name, code), which its scheduler still drives from.
--
-- failure_count is the reference's retry counter, incremented by the scheduler
-- after a failed run; first_failure_date stamps when the current failure streak
-- began. Both stay at their defaults for a successful run. method_direct_trigger
-- leaves them untouched, as the reference does.
--
-- ir_actions_server_id points at the action server the reference delegates
-- name/model_id/state/code to. godo stores those on the cron itself; the link
-- is recorded so the field surface matches, and the scheduler continues to use
-- godo's own columns.
ALTER TABLE ir_cron ADD COLUMN IF NOT EXISTS failure_count INTEGER DEFAULT 0;
ALTER TABLE ir_cron ADD COLUMN IF NOT EXISTS first_failure_date TIMESTAMP;
ALTER TABLE ir_cron ADD COLUMN IF NOT EXISTS ir_actions_server_id INTEGER REFERENCES ir_actions_server(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_ir_cron_actions_server ON ir_cron(ir_actions_server_id);
