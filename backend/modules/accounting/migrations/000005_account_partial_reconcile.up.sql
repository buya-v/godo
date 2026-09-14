-- Register-payment reconciliation (APP-ACC-001 slice 2).
--
-- The reference reconciles a payment against the invoice it settles by
-- creating an account.partial.reconcile row that links one debit line to one
-- credit line on the same reconcileable account (the invoice's receivable /
-- payable line and the payment's counterpart line). account.move's
-- amount_residual and payment_state are then computed from those partials:
-- a fully reconciled invoice is 'paid', a partially reconciled one 'partial',
-- an untouched one 'not_paid'.
--
-- godo had no partial-reconcile model, so the wizard below and the computed
-- invoice state had nothing to link. The table is created here; the model is
-- registered in modules/accounting/models.go.
CREATE TABLE IF NOT EXISTS account_partial_reconcile (
    id SERIAL PRIMARY KEY,
    debit_move_id INTEGER NOT NULL REFERENCES account_move_line(id) ON DELETE CASCADE,
    credit_move_id INTEGER NOT NULL REFERENCES account_move_line(id) ON DELETE CASCADE,
    amount NUMERIC(15, 2) NOT NULL DEFAULT 0.0,
    debit_amount_currency NUMERIC(15, 2) DEFAULT 0.0,
    credit_amount_currency NUMERIC(15, 2) DEFAULT 0.0,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_partial_reconcile_debit ON account_partial_reconcile(debit_move_id);
CREATE INDEX IF NOT EXISTS idx_account_partial_reconcile_credit ON account_partial_reconcile(credit_move_id);

-- account.payment.register is the transient wizard the web client opens from an
-- invoice (context active_model=account.move, active_ids=[invoice]). It carries
-- only the values the caller sets -- the journal, the payment date, the amount
-- -- because action_create_payments reads the invoice itself from active_ids
-- and derives the partner and direction. A transient table stores those inputs
-- while the wizard is open.
CREATE TABLE IF NOT EXISTS account_payment_register (
    id SERIAL PRIMARY KEY,
    payment_date DATE,
    journal_id INTEGER REFERENCES account_journal(id) ON DELETE SET NULL,
    amount NUMERIC(15, 2),
    payment_type VARCHAR(50),
    partner_type VARCHAR(50),
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    communication VARCHAR(255),
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);
