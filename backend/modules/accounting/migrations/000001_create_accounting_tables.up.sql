-- Accounting Module Tables

-- Account Type Table
CREATE TABLE IF NOT EXISTS account_account_type (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    type VARCHAR(50) NOT NULL,
    include_initial_balance BOOLEAN DEFAULT FALSE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_account_type_type ON account_account_type(type);

-- Account Table
CREATE TABLE IF NOT EXISTS account_account (
    id SERIAL PRIMARY KEY,
    code VARCHAR(64) NOT NULL,
    name VARCHAR(255) NOT NULL,
    user_type_id INTEGER REFERENCES account_account_type(id) ON DELETE SET NULL,
    internal_type VARCHAR(50),
    reconcile BOOLEAN DEFAULT FALSE,
    deprecated BOOLEAN DEFAULT FALSE,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    UNIQUE(code, company_id)
);

CREATE INDEX IF NOT EXISTS idx_account_account_code ON account_account(code);
CREATE INDEX IF NOT EXISTS idx_account_account_type ON account_account(user_type_id);
CREATE INDEX IF NOT EXISTS idx_account_account_company ON account_account(company_id);
CREATE INDEX IF NOT EXISTS idx_account_account_internal_type ON account_account(internal_type);

-- Journal Table
CREATE TABLE IF NOT EXISTS account_journal (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(10) NOT NULL,
    type VARCHAR(50) NOT NULL,
    default_account_id INTEGER REFERENCES account_account(id) ON DELETE SET NULL,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    UNIQUE(code, company_id)
);

CREATE INDEX IF NOT EXISTS idx_account_journal_type ON account_journal(type);
CREATE INDEX IF NOT EXISTS idx_account_journal_company ON account_journal(company_id);

-- Journal Entry (Account Move) Table
CREATE TABLE IF NOT EXISTS account_move (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    date DATE NOT NULL,
    ref VARCHAR(255),
    state VARCHAR(50) DEFAULT 'draft',
    move_type VARCHAR(50) DEFAULT 'entry',
    journal_id INTEGER NOT NULL REFERENCES account_journal(id) ON DELETE RESTRICT,
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    amount_total NUMERIC(15, 2) DEFAULT 0.0,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_move_date ON account_move(date);
CREATE INDEX IF NOT EXISTS idx_account_move_state ON account_move(state);
CREATE INDEX IF NOT EXISTS idx_account_move_journal ON account_move(journal_id);
CREATE INDEX IF NOT EXISTS idx_account_move_partner ON account_move(partner_id);
CREATE INDEX IF NOT EXISTS idx_account_move_type ON account_move(move_type);
CREATE INDEX IF NOT EXISTS idx_account_move_company ON account_move(company_id);
CREATE INDEX IF NOT EXISTS idx_account_move_name ON account_move(name);

-- Journal Entry Line (Account Move Line) Table
CREATE TABLE IF NOT EXISTS account_move_line (
    id SERIAL PRIMARY KEY,
    move_id INTEGER NOT NULL REFERENCES account_move(id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES account_account(id) ON DELETE RESTRICT,
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    name VARCHAR(255),
    debit NUMERIC(15, 2) DEFAULT 0.0,
    credit NUMERIC(15, 2) DEFAULT 0.0,
    balance NUMERIC(15, 2) DEFAULT 0.0,
    date DATE,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_move_line_move ON account_move_line(move_id);
CREATE INDEX IF NOT EXISTS idx_account_move_line_account ON account_move_line(account_id);
CREATE INDEX IF NOT EXISTS idx_account_move_line_partner ON account_move_line(partner_id);
CREATE INDEX IF NOT EXISTS idx_account_move_line_date ON account_move_line(date);
CREATE INDEX IF NOT EXISTS idx_account_move_line_company ON account_move_line(company_id);

-- Trigger to calculate balance from debit/credit
CREATE OR REPLACE FUNCTION calculate_move_line_balance()
RETURNS TRIGGER AS $$
BEGIN
    NEW.balance := NEW.debit - NEW.credit;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_move_line_balance ON account_move_line;
CREATE TRIGGER trigger_move_line_balance
    BEFORE INSERT OR UPDATE ON account_move_line
    FOR EACH ROW
    EXECUTE FUNCTION calculate_move_line_balance();

-- Insert default account types
INSERT INTO account_account_type (name, type, include_initial_balance) VALUES
    ('Receivable', 'receivable', TRUE),
    ('Payable', 'payable', TRUE),
    ('Bank and Cash', 'liquidity', TRUE),
    ('Current Assets', 'current_assets', TRUE),
    ('Non-current Assets', 'non_current_assets', TRUE),
    ('Fixed Assets', 'fixed_assets', TRUE),
    ('Current Liabilities', 'current_liabilities', TRUE),
    ('Non-current Liabilities', 'non_current_liabilities', TRUE),
    ('Equity', 'equity', TRUE),
    ('Current Year Earnings', 'equity_unaffected', TRUE),
    ('Income', 'income', FALSE),
    ('Other Income', 'income_other', FALSE),
    ('Expenses', 'expense', FALSE),
    ('Depreciation', 'expense_depreciation', FALSE),
    ('Cost of Revenue', 'expense_direct_cost', FALSE)
ON CONFLICT DO NOTHING;
