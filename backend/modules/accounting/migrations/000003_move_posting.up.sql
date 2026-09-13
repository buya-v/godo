-- account.move posting fields (APP-ACC-001).
--
-- The reference's account.move.action_post numbers a draft move from its
-- journal's sequence, stamps invoice_date with today when it is empty, and
-- then exposes a computed payment_state / amount_residual. godo's accounting
-- foundation modelled none of those columns, so a draft customer invoice
-- built by sale.advance.payment.inv could not be posted.
--
-- name sequencing: godo numbers moves from the shared ir_sequence row whose
-- code is account.invoice. Setting that row's prefix to the year pattern makes
-- next_by_code return "<year>/<5 digits>"; action_post prepends the journal's
-- code, giving the reference's journal-sequence form (e.g. INV/2026/00001).
-- The pattern is idempotent and guarded because a core-only database may not
-- have ir_sequence yet.
ALTER TABLE account_move ADD COLUMN IF NOT EXISTS invoice_date DATE;
ALTER TABLE account_move ADD COLUMN IF NOT EXISTS payment_state VARCHAR(50) DEFAULT 'not_paid';
ALTER TABLE account_move ADD COLUMN IF NOT EXISTS amount_residual NUMERIC(15, 2) DEFAULT 0.0;

DO $$
BEGIN
    IF to_regclass('public.ir_sequence') IS NOT NULL THEN
        INSERT INTO ir_sequence (name, code, prefix, suffix, padding, number_next, number_increment, active)
        VALUES ('Invoice', 'account.invoice', '%(year)s/', '', 5, 1, 1, TRUE)
        ON CONFLICT DO NOTHING;
        UPDATE ir_sequence SET prefix = '%(year)s/'
        WHERE code = 'account.invoice' AND prefix IS DISTINCT FROM '%(year)s/';
    END IF;
END $$;
