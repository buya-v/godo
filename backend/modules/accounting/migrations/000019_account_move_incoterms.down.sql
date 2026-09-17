-- Reverses 000019: an invoice no longer stores an Incoterms selection or the
-- named place it applies to.
DROP INDEX IF EXISTS idx_account_move_invoice_incoterm;
ALTER TABLE account_move DROP CONSTRAINT IF EXISTS account_move_invoice_incoterm_id_fkey;
ALTER TABLE account_move DROP COLUMN IF EXISTS incoterm_location;
ALTER TABLE account_move DROP COLUMN IF EXISTS invoice_incoterm_id;
