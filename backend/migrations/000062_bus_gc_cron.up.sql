-- BUS-001c: prune old realtime-bus notifications.
--
-- The reference garbage-collects bus rows in bus.bus._gc_messages, run by the
-- base autovacuum cron: with no bus.gc_retention_seconds ir.config_parameter it
-- deletes every row older than DEFAULT_GC_RETENTION_SECONDS = 60 * 60 * 24
-- (24 hours). godo has no autovacuum service, so this core migration schedules
-- the same deletion as its own daily ir_cron row. The scheduler binds
-- bus.bus._gc_messages to bus.GC through bus.RegisterCron, which main calls
-- after initializing the scheduler. The WHERE NOT EXISTS keeps the migration
-- idempotent on a database that already carries the row.
INSERT INTO ir_cron (
    name, model_name, code, interval_number, interval_type,
    numbercall, priority, active, nextcall
)
SELECT
    'Bus: prune old notifications', 'bus.bus', '_gc_messages', 1, 'days',
    -1, 50, TRUE, CURRENT_TIMESTAMP + INTERVAL '1 day'
WHERE NOT EXISTS (
    SELECT 1 FROM ir_cron WHERE model_name = 'bus.bus' AND code = '_gc_messages'
);
