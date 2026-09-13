-- Restore the pre-000003 prefix and drop the posting columns.
DO $$
BEGIN
    IF to_regclass('public.ir_sequence') IS NOT NULL THEN
        UPDATE ir_sequence SET prefix = 'INV'
        WHERE code = 'account.invoice' AND prefix = '%(year)s/';
    END IF;
END $$;

ALTER TABLE account_move DROP COLUMN IF EXISTS amount_residual;
ALTER TABLE account_move DROP COLUMN IF EXISTS payment_state;
ALTER TABLE account_move DROP COLUMN IF EXISTS invoice_date;
