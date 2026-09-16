-- account.payment.term / account.payment.term.line model surface
-- (APP-ACC-001d, first slice).
--
-- The pinned reference's account.payment.term is the schedule that turns an
-- invoice into due dates and account.payment.term.line is one step of it. godo
-- had neither model nor table, so APP-ACC-001's due-date leg could not be
-- compared. This migration creates only the two tables and the foreign keys
-- the reference carries: the term's company (res_company) and the line's term
-- (account_payment_term, cascade-deleted with it). Wiring a term into an
-- invoice's due-date computation is NOT implemented here and remains open.
--
-- The reference's note is html; godo stores it as TEXT and declares the field
-- html, matching the reference's type. value / delay_type keep the reference's
-- selection values, and nb_days / days_next_month carry the day count the
-- delay type applies.
CREATE TABLE IF NOT EXISTS account_payment_term (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    note TEXT,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_payment_term_company ON account_payment_term(company_id);

CREATE TABLE IF NOT EXISTS account_payment_term_line (
    id SERIAL PRIMARY KEY,
    payment_id INTEGER NOT NULL REFERENCES account_payment_term(id) ON DELETE CASCADE,
    value VARCHAR(255) NOT NULL,
    value_amount NUMERIC(15, 2) DEFAULT 0.0,
    delay_type VARCHAR(255) NOT NULL,
    nb_days INTEGER DEFAULT 0,
    days_next_month VARCHAR(255),
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_account_payment_term_line_payment ON account_payment_term_line(payment_id);
