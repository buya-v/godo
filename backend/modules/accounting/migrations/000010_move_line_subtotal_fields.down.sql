-- Reverses 000010: drops the invoice line amount columns.
ALTER TABLE account_move_line DROP COLUMN IF EXISTS price_total;
ALTER TABLE account_move_line DROP COLUMN IF EXISTS price_subtotal;
ALTER TABLE account_move_line DROP COLUMN IF EXISTS discount;
