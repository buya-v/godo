-- ACC-TAX-001: account.tax and the account.move.line tax_ids relation.
--
-- godo modelled no account.tax, so every invoice line was tax-free and
-- price_total equalled price_subtotal (TECH-004c). This adds the reference's
-- tax table, the many2many junction it calls account_move_line_account_tax_rel
-- and the Internal User read access the reference grants on account.tax.
--
-- A module upgrade bootstraps the module's models into ir_model before running
-- its migrations, but a fresh install creates the schema first, so the
-- ir_model row is inserted explicitly and idempotently (the same trap
-- 000006 in mail hit) to guarantee the access row has a model to join.

CREATE TABLE IF NOT EXISTS account_tax (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    amount NUMERIC(15, 6) DEFAULT 0.0,
    amount_type VARCHAR(32) DEFAULT 'percent',
    type_tax_use VARCHAR(32) DEFAULT 'sale',
    tax_scope VARCHAR(32),
    price_include BOOLEAN DEFAULT FALSE,
    price_include_override VARCHAR(32),
    include_base_amount BOOLEAN DEFAULT FALSE,
    is_base_affected BOOLEAN DEFAULT TRUE,
    tax_exigibility VARCHAR(32) DEFAULT 'on_invoice',
    active BOOLEAN DEFAULT TRUE,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    country_id INTEGER REFERENCES res_country(id) ON DELETE SET NULL,
    sequence INTEGER NOT NULL DEFAULT 1,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_tax_company ON account_tax(company_id);
CREATE INDEX IF NOT EXISTS idx_account_tax_type_tax_use ON account_tax(type_tax_use);

CREATE TABLE IF NOT EXISTS account_move_line_account_tax_rel (
    account_move_line_id INTEGER NOT NULL REFERENCES account_move_line(id) ON DELETE CASCADE,
    account_tax_id INTEGER NOT NULL REFERENCES account_tax(id) ON DELETE CASCADE,
    PRIMARY KEY (account_move_line_id, account_tax_id)
);

INSERT INTO ir_model (model, name, state, create_date, write_date)
SELECT 'account.tax', 'Tax', 'manual', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM ir_model WHERE model = 'account.tax');

-- The reference's own access row: base.group_user (Internal User) may read
-- taxes, while create/write/unlink stay with the accounting groups godo does
-- not model yet.
INSERT INTO ir_model_access (
    name, model_id, group_id,
    perm_read, perm_write, perm_create, perm_unlink,
    active, create_date, write_date
)
SELECT 'account.tax internal user', m.id, g.id, true, false, false, false, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'account.tax' AND g.name = 'Internal User'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'account.tax internal user');
