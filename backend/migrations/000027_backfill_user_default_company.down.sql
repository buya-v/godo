-- Backfill is intentionally not reversed: clearing user companies would
-- destroy pre-existing administrator configuration on downgrade.
SELECT 1;
