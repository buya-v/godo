-- TECH-003c: drop the godo-only ir.cron.doall column.
--
-- Per-field decision for the three godo-only ir.cron columns the generational
-- survey flagged (cron_expression, numbercall, doall): cron_expression and
-- numbercall are load-bearing and are RECORDED as deliberate godo extensions
-- (see backend/internal/cron/scheduler.go and the registry comment); doall is
-- inert and is dropped here.
--
-- doall ("Execute Missed") is selected into CronJob.DoAll by every job-loading
-- query, but no path branches on it: runPendingJobs claims and runs each due
-- row once and reschedules it forward, and backend/internal/cron contains no
-- missed-run catch-up at all, so the flag has never controlled a run. The
-- pinned Odoo 17/18 reference removed the column. Data measured on godo_oh
-- before the drop: 5 ir_cron rows, 0 with doall true, so no scheduling
-- behaviour is given up. The guard below refuses to drop the column if a row
-- does carry doall = true, rather than discarding that flag silently.
--
-- ir_cron.doall is created by core migration 000021, so on a fresh database the
-- column exists before this module migration runs and is dropped here too.

DO $$
DECLARE
    missed_runs integer := 0;
BEGIN
    IF to_regclass('ir_cron') IS NOT NULL
       AND EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = current_schema()
                     AND table_name = 'ir_cron' AND column_name = 'doall') THEN
        EXECUTE 'SELECT count(*) FROM ir_cron WHERE doall IS TRUE' INTO missed_runs;
    END IF;
    IF missed_runs > 0 THEN
        RAISE EXCEPTION 'TECH-003c: refusing to drop ir_cron.doall -- % row(s) carry doall = true; record the divergence instead of discarding it', missed_runs;
    END IF;
END $$;

ALTER TABLE ir_cron DROP COLUMN IF EXISTS doall;
