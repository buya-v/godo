-- Reverses 000020: an invoice no longer stores a delivery date.
ALTER TABLE account_move DROP COLUMN IF EXISTS delivery_date;
