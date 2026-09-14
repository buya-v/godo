-- account.payment (APP-ACC-001, slice 1).
--
-- The reference's account.payment records a payment on a bank/cash journal and,
-- on action_post, creates and posts a balanced account.move. godo had no
-- payment model at all, so this migration creates the table and seeds the
-- module data a payment needs: a bank journal (BNK1, type bank), the
-- outstanding receipts/payments accounts the reference's bank journal points at
-- (101403 / 101404), the receivable and payable accounts a customer/supplier
-- payment settles against (121000 / 211000), the bank account the journal
-- names (101401), and the ir_sequence row action_post numbers the payment's
-- journal entry from.
--
-- The reference's default chart carries these codes and names; godo's dev
-- database held no account_journal rows at all, so without the seeds a payment
-- could neither be created (no journal) nor posted (no accounts). Every seed
-- is guarded so the migration is safe on a database that already has them.
CREATE TABLE IF NOT EXISTS account_payment (
    id SERIAL PRIMARY KEY,
    move_id INTEGER REFERENCES account_move(id) ON DELETE SET NULL,
    journal_id INTEGER NOT NULL REFERENCES account_journal(id) ON DELETE RESTRICT,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    partner_type VARCHAR(50) DEFAULT 'customer',
    payment_type VARCHAR(50) DEFAULT 'inbound',
    amount NUMERIC(15, 2) DEFAULT 0.0,
    outstanding_account_id INTEGER REFERENCES account_account(id) ON DELETE SET NULL,
    destination_account_id INTEGER REFERENCES account_account(id) ON DELETE SET NULL,
    date DATE NOT NULL,
    state VARCHAR(50) DEFAULT 'draft',
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_payment_journal ON account_payment(journal_id);
CREATE INDEX IF NOT EXISTS idx_account_payment_partner ON account_payment(partner_id);
CREATE INDEX IF NOT EXISTS idx_account_payment_state ON account_payment(state);
CREATE INDEX IF NOT EXISTS idx_account_payment_move ON account_payment(move_id);

DO $$
DECLARE
    v_company INTEGER;
BEGIN
    SELECT id INTO v_company FROM res_company ORDER BY id LIMIT 1;

    -- The reference's outstanding receipts / payments accounts (asset current).
    INSERT INTO account_account (code, name, user_type_id, internal_type, reconcile, company_id)
    SELECT '101403', 'Outstanding Receipts',
           (SELECT id FROM account_account_type WHERE type = 'current_assets' LIMIT 1),
           'current_assets', TRUE, v_company
    WHERE NOT EXISTS (SELECT 1 FROM account_account WHERE code = '101403');

    INSERT INTO account_account (code, name, user_type_id, internal_type, reconcile, company_id)
    SELECT '101404', 'Outstanding Payments',
           (SELECT id FROM account_account_type WHERE type = 'current_assets' LIMIT 1),
           'current_assets', TRUE, v_company
    WHERE NOT EXISTS (SELECT 1 FROM account_account WHERE code = '101404');

    -- The receivable / payable accounts a customer / supplier payment settles.
    INSERT INTO account_account (code, name, user_type_id, internal_type, reconcile, company_id)
    SELECT '121000', 'Account Receivable',
           (SELECT id FROM account_account_type WHERE type = 'receivable' LIMIT 1),
           'receivable', TRUE, v_company
    WHERE NOT EXISTS (SELECT 1 FROM account_account WHERE code = '121000');

    INSERT INTO account_account (code, name, user_type_id, internal_type, reconcile, company_id)
    SELECT '211000', 'Account Payable',
           (SELECT id FROM account_account_type WHERE type = 'payable' LIMIT 1),
           'payable', TRUE, v_company
    WHERE NOT EXISTS (SELECT 1 FROM account_account WHERE code = '211000');

    -- The bank account the BNK1 journal names as its default.
    INSERT INTO account_account (code, name, user_type_id, internal_type, reconcile, company_id)
    SELECT '101401', 'Bank',
           (SELECT id FROM account_account_type WHERE type = 'liquidity' LIMIT 1),
           'liquidity', FALSE, v_company
    WHERE NOT EXISTS (SELECT 1 FROM account_account WHERE code = '101401');

    INSERT INTO account_journal (name, code, type, default_account_id, company_id, active)
    SELECT 'Bank', 'BNK1', 'bank',
           (SELECT id FROM account_account WHERE code = '101401' ORDER BY id LIMIT 1),
           v_company, TRUE
    WHERE NOT EXISTS (SELECT 1 FROM account_journal WHERE code = 'BNK1');
END $$;

-- action_post numbers the payment's journal entry from the bank payment
-- sequence; the name is the reference's P<journal code>/<year>/<number> form.
DO $$
BEGIN
    IF to_regclass('ir_sequence') IS NOT NULL THEN
        INSERT INTO ir_sequence (name, code, prefix, suffix, padding, number_next, number_increment, active)
        SELECT 'Payment Bank', 'account.payment.bank', '%(year)s/', '', 5, 1, 1, TRUE
        WHERE NOT EXISTS (SELECT 1 FROM ir_sequence WHERE code = 'account.payment.bank');
    END IF;
END $$;
