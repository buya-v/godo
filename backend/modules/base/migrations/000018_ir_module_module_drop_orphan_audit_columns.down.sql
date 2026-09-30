-- Reverses 000018 by re-adding ir_module_module.created_at and updated_at with
-- the DEFAULT CURRENT_TIMESTAMP they carried in 000001_initial_schema, so the
-- table's shape matches the state before the drop.
--
-- What it cannot restore is the values: the original pair was itself an
-- artifact of 000034, which left this table alone and left 17 of its 18 rows
-- sharing a single backfill timestamp. Those values are gone once the columns
-- are dropped. Adding a column with a volatile DEFAULT fills every existing row
-- with the ALTER's own now(), so the re-added columns are once again artificial
-- rather than the previous history; the real history in create_date/write_date
-- is unaffected.
ALTER TABLE ir_module_module ADD COLUMN IF NOT EXISTS created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP;
ALTER TABLE ir_module_module ADD COLUMN IF NOT EXISTS updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP;
