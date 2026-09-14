-- Reverting 000055 cannot restore the duplicate menus it removes: they were
-- leaked rows with no external ID and no way to tell them apart from rows that
-- were always absent. This migration is intentionally a no-op on rollback.
SELECT 1;
