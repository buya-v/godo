-- Reverses 000014: re-adds the godo-only ir.cron.doall column with its default
-- and comment. Dropping it changed no served behaviour -- the scheduler read it
-- into its struct but never branched on it -- so there is nothing else to
-- restore and no scheduling state depends on the column's absence.

ALTER TABLE ir_cron ADD COLUMN IF NOT EXISTS doall BOOLEAN DEFAULT FALSE;
COMMENT ON COLUMN ir_cron.doall IS 'Execute missed runs when server was down';
