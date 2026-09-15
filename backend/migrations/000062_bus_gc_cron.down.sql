-- BUS-001c: remove the scheduled bus notification GC row.
DELETE FROM ir_cron WHERE model_name = 'bus.bus' AND code = '_gc_messages';
