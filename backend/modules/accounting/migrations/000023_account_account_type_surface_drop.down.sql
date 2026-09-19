-- Reverse APP-ACC-001t: restore account.account's Odoo 15/16 type surface.
--
-- This restores the pre-000023 shape the module migration 000001/000004 built:
-- account_account_type (15 seeded rows) and account_account.user_type_id and
-- internal_type, with account_type renamed back to internal_type. The reverse
-- mapping in 000022's down.sql already turns the reference vocabulary back into
-- godo's four older spellings; the user_type_id backfill below re-derives the
-- many2one from that restored vocabulary and leaves the six new-only values
-- (asset_prepayments, liability_credit_card, off_balance, and the
-- non_current/fixed variants) NULL, because the old model had no counterpart.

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

INSERT INTO account_account_type (name, type, include_initial_balance)
SELECT * FROM (VALUES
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
) AS seed(name, type, include_initial_balance)
WHERE NOT EXISTS (SELECT 1 FROM account_account_type);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema()
                 AND table_name = 'account_account'
                 AND column_name = 'account_type')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
                       WHERE table_schema = current_schema()
                         AND table_name = 'account_account'
                         AND column_name = 'internal_type') THEN
        ALTER TABLE account_account RENAME COLUMN account_type TO internal_type;
    END IF;
END $$;

ALTER TABLE account_account ADD COLUMN IF NOT EXISTS internal_type VARCHAR(50);
ALTER TABLE account_account ADD COLUMN IF NOT EXISTS user_type_id INTEGER
    REFERENCES account_account_type(id) ON DELETE SET NULL;

UPDATE account_account a
SET user_type_id = t.id
FROM account_account_type t
WHERE a.user_type_id IS NULL
  AND t.type = CASE a.internal_type
        WHEN 'asset_receivable'    THEN 'receivable'
        WHEN 'asset_cash'          THEN 'liquidity'
        WHEN 'asset_current'       THEN 'current_assets'
        WHEN 'asset_non_current'   THEN 'non_current_assets'
        WHEN 'asset_fixed'         THEN 'fixed_assets'
        WHEN 'liability_payable'   THEN 'payable'
        WHEN 'liability_current'   THEN 'current_liabilities'
        WHEN 'liability_non_current' THEN 'non_current_liabilities'
        WHEN 'equity'              THEN 'equity'
        WHEN 'equity_unaffected'   THEN 'equity_unaffected'
        WHEN 'income'              THEN 'income'
        WHEN 'income_other'        THEN 'income_other'
        WHEN 'expense'             THEN 'expense'
        WHEN 'expense_depreciation' THEN 'expense_depreciation'
        WHEN 'expense_direct_cost' THEN 'expense_direct_cost'
    END;

CREATE INDEX IF NOT EXISTS idx_account_account_type ON account_account(user_type_id);
CREATE INDEX IF NOT EXISTS idx_account_account_internal_type ON account_account(internal_type);

-- Restore the arch 000007 installed: user_type_id/internal_type/company_id by
-- default, matching the pre-000023 data/views.xml.
UPDATE ir_ui_view
SET arch = '<list string="Chart of Accounts">
    <field name="code"/>
    <field name="name"/>
    <field name="user_type_id"/>
    <field name="internal_type"/>
    <field name="reconcile"/>
    <field name="company_id"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.account' AND type = 'list' AND name = 'account.account.list';

UPDATE ir_ui_view
SET arch = '<form string="Account">
    <sheet>
        <group>
            <group>
                <field name="code"/>
                <field name="name"/>
                <field name="user_type_id"/>
            </group>
            <group>
                <field name="internal_type"/>
                <field name="reconcile"/>
                <field name="deprecated"/>
                <field name="company_id"/>
            </group>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.account' AND type = 'form' AND name = 'account.account.form';
