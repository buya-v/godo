-- Bank statement model surface (APP-ACC-001c, first slice).
--
-- The reference's account.bank.statement is the header a bank reconciliation
-- is performed against and account.bank.statement.line is one statement row.
-- godo had neither model nor table, which is why APP-ACC-001 could not be
-- verified for its bank-statement leg. This migration creates only the two
-- tables and the foreign keys between them and the models they name; the
-- reconciliation itself, matching a line to a journal item, and any effect on
-- account.move.payment_state are NOT implemented here and remain open.
--
-- The reference's balance_start, balance_end_real and line amount are monetary;
-- godo stores money as NUMERIC(15,2) here, matching the float fields other
-- accounting models expose. The reference additionally stores company_id and
-- currency_id on both tables and, on the line, the account.move fields it
-- inherits (move_id, journal_id, date, company_id); those columns are not part
-- of this slice.
CREATE TABLE IF NOT EXISTS account_bank_statement (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255),
    date DATE,
    balance_start NUMERIC(15, 2) DEFAULT 0.0,
    balance_end_real NUMERIC(15, 2) DEFAULT 0.0,
    journal_id INTEGER REFERENCES account_journal(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_bank_statement_journal ON account_bank_statement(journal_id);

CREATE TABLE IF NOT EXISTS account_bank_statement_line (
    id SERIAL PRIMARY KEY,
    statement_id INTEGER REFERENCES account_bank_statement(id) ON DELETE CASCADE,
    amount NUMERIC(15, 2) DEFAULT 0.0,
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    payment_ref VARCHAR(255),
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_bank_statement_line_statement ON account_bank_statement_line(statement_id);
CREATE INDEX IF NOT EXISTS idx_account_bank_statement_line_partner ON account_bank_statement_line(partner_id);
