-- Reverses 000015: re-adds the godo-only ir.module.module.version column.
--
-- The column held the manifest version captured at first registration; that
-- value is not reconstructible (StateManager.SetState never advanced it and it
-- diverged from latest_version once a module was upgraded), and nothing ever
-- read it, so the re-added column is left NULL rather than backfilled with a
-- misleading value.

ALTER TABLE ir_module_module ADD COLUMN IF NOT EXISTS version VARCHAR(50);
