-- account.payment.method (APP-ACC-001e).
--
-- The reference's account.payment.method is the small dictionary of payment
-- methods the payment flow selects from. It ships exactly two rows, the
-- inbound and outbound manual methods, held under the xmlids
-- account.account_payment_method_manual_in and
-- account.account_payment_method_manual_out; account.payment.method.line
-- points back at them and account.payment.payment_method_line_id points at
-- those lines. godo had no account.payment.method model or table at all, so
-- a payment method could not be resolved or compared against the reference.
--
-- This migration creates the table and seeds the reference's two manual
-- methods with the same name, code and payment_type the reference ships
-- ("Manual Payment" / "manual" / inbound|outbound), each registered in
-- ir_model_data under the reference's own xmlid so a comparison can resolve
-- the seeded row from the xmlid. Every insert is guarded, so re-applying the
-- migration is safe on a database that already holds the rows.
--
-- Only the method dictionary is modelled here. account.payment.method.line,
-- account.payment.payment_method_line_id and any change to how a payment is
-- registered are NOT part of this slice and remain open.
CREATE TABLE IF NOT EXISTS account_payment_method (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(255) NOT NULL,
    payment_type VARCHAR(50) NOT NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_payment_method_code ON account_payment_method(code);
CREATE INDEX IF NOT EXISTS idx_account_payment_method_type ON account_payment_method(payment_type);

DO $$
DECLARE
    v_in INTEGER;
    v_out INTEGER;
BEGIN
    INSERT INTO account_payment_method (name, code, payment_type)
    SELECT 'Manual Payment', 'manual', 'inbound'
    WHERE NOT EXISTS (
        SELECT 1 FROM account_payment_method WHERE code = 'manual' AND payment_type = 'inbound'
    );
    SELECT id INTO v_in FROM account_payment_method
    WHERE code = 'manual' AND payment_type = 'inbound' ORDER BY id LIMIT 1;

    INSERT INTO account_payment_method (name, code, payment_type)
    SELECT 'Manual Payment', 'manual', 'outbound'
    WHERE NOT EXISTS (
        SELECT 1 FROM account_payment_method WHERE code = 'manual' AND payment_type = 'outbound'
    );
    SELECT id INTO v_out FROM account_payment_method
    WHERE code = 'manual' AND payment_type = 'outbound' ORDER BY id LIMIT 1;

    -- The reference's own xmlids, so a comparison can resolve each seeded row
    -- from module + name rather than from a physical id.
    INSERT INTO ir_model_data (module, name, model, res_id)
    VALUES ('account', 'account_payment_method_manual_in', 'account.payment.method', v_in)
    ON CONFLICT (module, name) DO UPDATE
        SET model = EXCLUDED.model, res_id = EXCLUDED.res_id;

    INSERT INTO ir_model_data (module, name, model, res_id)
    VALUES ('account', 'account_payment_method_manual_out', 'account.payment.method', v_out)
    ON CONFLICT (module, name) DO UPDATE
        SET model = EXCLUDED.model, res_id = EXCLUDED.res_id;
END $$;
