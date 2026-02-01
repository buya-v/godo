-- Drop cron table
DROP INDEX IF EXISTS idx_ir_cron_priority;
DROP INDEX IF EXISTS idx_ir_cron_nextcall;
DROP INDEX IF EXISTS idx_ir_cron_active;
DROP TABLE IF EXISTS ir_cron;
