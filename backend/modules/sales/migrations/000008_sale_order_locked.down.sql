-- Reverses 000008: godo is back to having no locked flag, so action_lock/
-- action_unlock and the locked-order cancel guard have nothing to read.
ALTER TABLE sale_order DROP COLUMN IF EXISTS locked;
