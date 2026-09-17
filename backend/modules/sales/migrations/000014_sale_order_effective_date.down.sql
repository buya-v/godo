-- Reverses 000014: an order no longer stores the completion date of its
-- first delivery.
ALTER TABLE sale_order DROP COLUMN IF EXISTS effective_date;
