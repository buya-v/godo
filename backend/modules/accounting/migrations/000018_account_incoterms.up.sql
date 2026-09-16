-- account.incoterms model surface (APP-ACC-001f, first slice).
--
-- The pinned reference's account.incoterms is the data-bearing Incoterms
-- reference table godo did not register; the 2026-09-16 model sweep found it
-- as the only absent, data-bearing model on the reference's accounting
-- surface. godo had no model and no table, so this migration creates the
-- table, seeds the reference's 11 incoterms and records them under the
-- reference's own xmlids (module "account", name incoterm_<CODE>) so a
-- comparison can resolve each godo row by code.
--
-- The reference's stored surface is name (char, required, translated), code
-- (char, required, size 3) and active (boolean, default true); godo does not
-- model char size, so code is a plain VARCHAR(3) here.
--
-- Wiring the model into invoicing or delivery is deliberately NOT done here
-- and remains open: the reference exposes account.move.invoice_incoterm_id,
-- account.move.incoterm_location, sale.order.incoterm and
-- sale.order.incoterm_location, none of which this slice adds.
CREATE TABLE IF NOT EXISTS account_incoterms (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(3) NOT NULL,
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

-- Seed the pinned reference's 11 incoterms (name and three-letter code), in
-- the reference's own order. The guard makes re-applying the migration a
-- no-op instead of duplicating rows.
INSERT INTO account_incoterms (name, code, active)
SELECT v.name, v.code, TRUE
FROM (VALUES
    ('EX WORKS', 'EXW'),
    ('FREE CARRIER', 'FCA'),
    ('FREE ALONGSIDE SHIP', 'FAS'),
    ('FREE ON BOARD', 'FOB'),
    ('COST AND FREIGHT', 'CFR'),
    ('COST, INSURANCE AND FREIGHT', 'CIF'),
    ('CARRIAGE PAID TO', 'CPT'),
    ('CARRIAGE AND INSURANCE PAID TO', 'CIP'),
    ('DELIVERED AT PLACE UNLOADED', 'DPU'),
    ('DELIVERED AT PLACE', 'DAP'),
    ('DELIVERED DUTY PAID', 'DDP')
) AS v(name, code)
WHERE NOT EXISTS (SELECT 1 FROM account_incoterms i WHERE i.code = v.code);

-- The reference's xmlids for the rows above, so a comparison resolves a godo
-- row the same way it resolves the reference's (by module + name, then code).
INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'account', 'incoterm_' || i.code, 'account.incoterms', i.id
FROM account_incoterms i
WHERE i.code IN ('EXW', 'FCA', 'FAS', 'FOB', 'CFR', 'CIF', 'CPT', 'CIP', 'DPU', 'DAP', 'DDP')
ON CONFLICT (module, name) DO NOTHING;
