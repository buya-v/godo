-- VIEW-001: res.company.quotation_validity_days is the input sale.order's
-- validity_date is computed from. The reference defines it in the sale module
-- (addons/sale/models/res_company.py) as an integer defaulting to 30 with a
-- non-negative check, and sale_order._compute_validity_date reads it. godo had
-- no column, so validity_date could not be derived from the company.
ALTER TABLE res_company
    ADD COLUMN IF NOT EXISTS quotation_validity_days INTEGER NOT NULL DEFAULT 30;

-- Mirror the reference's check_quotation_validity_days constraint: a negative
-- validity would silently disable expiration (the compute only uses days > 0),
-- which is what the reference rejects at write time.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'res_company_quotation_validity_days_check') THEN
        ALTER TABLE res_company ADD CONSTRAINT res_company_quotation_validity_days_check
            CHECK (quotation_validity_days >= 0);
    END IF;
END $$;
