-- Revert VIEW-001's company quotation validity input.
ALTER TABLE res_company DROP CONSTRAINT IF EXISTS res_company_quotation_validity_days_check;
ALTER TABLE res_company DROP COLUMN IF EXISTS quotation_validity_days;
