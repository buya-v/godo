-- res.currency: godo had no currency model at all, while res_company.currency_id
-- has existed as a bare INTEGER since the initial schema and the company views
-- already render it. The column pointed at nothing.
--
-- Fields follow the reference's stored set. rate/rate_ids are deliberately NOT
-- included: they need a res.currency.rate model and a rate-resolution date
-- context, which is its own piece of work; a currency without rates is still
-- correct for formatting amounts and for the company relation, which is what
-- the dangling column needed.
CREATE TABLE IF NOT EXISTS res_currency (
    id SERIAL PRIMARY KEY,
    name VARCHAR(8) NOT NULL,
    symbol VARCHAR(16) NOT NULL,
    full_name VARCHAR(128),
    -- DOUBLE PRECISION, not NUMERIC: the field is declared float and the
    -- reference returns a float. pgx renders NUMERIC as a string, so the ORM
    -- answered rounding as "0.010000" where the reference answers 0.01.
    rounding DOUBLE PRECISION DEFAULT 0.01,
    decimal_places INTEGER DEFAULT 2,
    position VARCHAR(8) DEFAULT 'after',
    iso_numeric INTEGER,
    currency_unit_label VARCHAR(64),
    currency_subunit_label VARCHAR(64),
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

-- The ISO code identifies a currency, so a duplicate is a data error.
CREATE UNIQUE INDEX IF NOT EXISTS idx_res_currency_name ON res_currency(name);

-- position mirrors the reference's selection, which has exactly two values.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'res_currency_position_check') THEN
        ALTER TABLE res_currency ADD CONSTRAINT res_currency_position_check
            CHECK (position IN ('before', 'after'));
    END IF;
END $$;

-- Seed data taken from the pinned Odoo 18 reference itself rather than typed by
-- hand, so symbols, rounding, decimal places and symbol position match it
-- exactly. This is a working subset, not the reference's full 170: the rest can
-- be added as data without a schema change.
INSERT INTO res_currency (name, symbol, full_name, rounding, decimal_places, position, iso_numeric, currency_unit_label, active)
VALUES
    ('AED', 'د.إ', 'United Arab Emirates dirham', 0.01, 2, 'after', 784, 'Dirham', TRUE),
    ('ARS', '$', 'Argentine peso', 0.01, 2, 'before', 32, 'Peso', TRUE),
    ('AUD', '$', 'Australian dollar', 0.01, 2, 'before', 36, 'Dollars', TRUE),
    ('BDT', '৳', 'Bangladeshi taka', 0.01, 2, 'after', 50, 'Taka', TRUE),
    ('BGN', 'лв', 'Bulgarian lev', 0.01, 2, 'after', 975, 'Lev', TRUE),
    ('BRL', 'R$', 'Brazilian real', 0.01, 2, 'before', 986, 'Real', TRUE),
    ('CAD', '$', 'Canadian dollar', 0.01, 2, 'after', 124, 'Dollars', TRUE),
    ('CHF', 'CHF', 'Swiss franc', 0.01, 2, 'before', 756, 'Franc', TRUE),
    ('CLP', '$', 'Chilean peso', 1.0, 0, 'before', 152, 'Peso', TRUE),
    ('CNY', '¥', 'Chinese yuan', 0.01, 2, 'before', 156, 'Yuan', TRUE),
    ('COP', '$', 'Colombian peso', 0.01, 2, 'before', 170, 'Peso', TRUE),
    ('CZK', 'Kč', 'Czech koruna', 0.01, 2, 'after', 203, 'Koruna', TRUE),
    ('DKK', 'kr', 'Danish krone', 0.01, 2, 'before', 208, 'Krone', TRUE),
    ('DZD', 'DA', 'Algerian dinar', 0.01, 2, 'after', 12, 'Dinar', TRUE),
    ('EGP', 'LE', 'Egyptian pound', 0.01, 2, 'after', 818, 'Pound', TRUE),
    ('EUR', '€', 'Euro', 0.01, 2, 'after', 978, 'Euros', TRUE),
    ('GBP', '£', 'Pound sterling', 0.01, 2, 'before', 826, 'Sterling', TRUE),
    ('HKD', '$', 'Hong Kong dollar', 0.01, 2, 'before', 344, 'Dollars', TRUE),
    ('HUF', 'Ft', 'Hungarian forint', 0.01, 2, 'after', 348, 'Forint', TRUE),
    ('IDR', 'Rp', 'Indonesian rupiah', 0.01, 2, 'before', 360, 'Rupiah', TRUE),
    ('ILS', '₪', 'Israeli new shekel', 0.01, 2, 'before', 376, 'Shekel', TRUE),
    ('INR', '₹', 'Indian rupee', 0.01, 2, 'before', 356, 'Rupees', TRUE),
    ('JPY', '¥', 'Japanese yen', 1.0, 0, 'before', 392, 'Yen', TRUE),
    ('KES', 'KSh', 'Kenyan shilling', 0.01, 2, 'after', 404, 'Shilling', TRUE),
    ('KRW', '₩', 'South Korean won', 1.0, 0, 'before', 410, 'Won', TRUE),
    ('LKR', 'Rs', 'Sri Lankan rupee', 0.01, 2, 'after', 144, 'Rupee', TRUE),
    ('MAD', 'DH', 'Moroccan dirham', 0.01, 2, 'after', 504, 'Dirham', TRUE),
    ('MNT', '₮', 'Mongolian tögrög', 0.01, 2, 'after', 496, 'Tugrik', TRUE),
    ('MXN', '$', 'Mexican peso', 0.01, 2, 'before', 484, 'Pesos', TRUE),
    ('MYR', 'RM', 'Malaysian ringgit', 0.01, 2, 'before', 458, 'Ringgit', TRUE),
    ('NGN', '₦', 'Nigerian naira', 0.01, 2, 'after', 566, 'Naira', TRUE),
    ('NOK', 'kr', 'Norwegian krone', 0.01, 2, 'before', 578, 'Krone', TRUE),
    ('NZD', '$', 'New Zealand dollar', 0.01, 2, 'before', 554, 'Dollars', TRUE),
    ('PEN', 'S/', 'Peruvian sol', 0.01, 2, 'before', 604, 'Soles', TRUE),
    ('PHP', '₱', 'Philippine peso', 0.01, 2, 'after', 608, 'Peso', TRUE),
    ('PKR', 'Rs.', 'Pakistani rupee', 0.01, 2, 'after', 586, 'Rupee', TRUE),
    ('PLN', 'zł', 'Polish złoty', 0.01, 2, 'after', 985, 'Zloty', TRUE),
    ('RON', 'lei', 'Romanian leu', 0.01, 2, 'after', 946, 'Leu', TRUE),
    ('RUB', 'руб', 'Russian ruble', 0.01, 2, 'after', 643, 'Ruble', TRUE),
    ('SAR', 'SR', 'Saudi riyal', 0.01, 2, 'after', 682, 'Riyal', TRUE),
    ('SEK', 'kr', 'Swedish krona', 0.01, 2, 'after', 752, 'Krona', TRUE),
    ('SGD', 'S$', 'Singapore dollar', 0.01, 2, 'before', 702, 'Dollars', TRUE),
    ('THB', '฿', 'Thai baht', 0.01, 2, 'after', 764, 'Baht', TRUE),
    ('TND', 'DT', 'Tunisian dinar', 0.001, 3, 'after', 788, 'Dinar', TRUE),
    ('TRY', '₺', 'Turkish lira', 0.01, 2, 'after', 949, 'Lira', TRUE),
    ('TWD', 'NT$', 'New Taiwan dollar', 1.0, 0, 'after', 901, 'Dollars', TRUE),
    ('UAH', '₴', 'Ukraine Hryvnia', 0.01, 2, 'after', 980, 'Hryvnia', TRUE),
    ('USD', '$', 'United States dollar', 0.01, 2, 'before', 840, 'Dollars', TRUE),
    ('VND', '₫', 'Vietnamese đồng', 1.0, 0, 'after', 704, 'Dong', TRUE),
    ('ZAR', 'R', 'South African rand', 0.01, 2, 'before', 710, 'Rand', TRUE)
ON CONFLICT (name) DO NOTHING;

-- Point the long-dangling company column at the new table. It is left nullable
-- where the reference makes it required: existing rows have no currency and
-- failing their next write would be a worse outcome than a NULL. Existing
-- companies are given USD.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'res_company_currency_id_fkey') THEN
        ALTER TABLE res_company ADD CONSTRAINT res_company_currency_id_fkey
            FOREIGN KEY (currency_id) REFERENCES res_currency(id) ON DELETE SET NULL;
    END IF;
END $$;

UPDATE res_company
SET currency_id = (SELECT id FROM res_currency WHERE name = 'USD')
WHERE currency_id IS NULL;
