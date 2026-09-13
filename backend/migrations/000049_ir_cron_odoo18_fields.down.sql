DROP INDEX IF EXISTS idx_ir_cron_actions_server;
ALTER TABLE ir_cron DROP COLUMN IF EXISTS ir_actions_server_id;
ALTER TABLE ir_cron DROP COLUMN IF EXISTS first_failure_date;
ALTER TABLE ir_cron DROP COLUMN IF EXISTS failure_count;
