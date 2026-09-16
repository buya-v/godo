-- BUS-001f down migration: remove bus.presence, its access row and its
-- ir_model row.
DELETE FROM ir_model_access WHERE name = 'bus.presence';
DELETE FROM ir_model WHERE model = 'bus.presence';
DROP TABLE IF EXISTS bus_presence;
