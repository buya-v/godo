-- Drop res.currency and the company foreign key it backs.
ALTER TABLE res_company DROP CONSTRAINT IF EXISTS res_company_currency_id_fkey;
UPDATE res_company SET currency_id = NULL;
DROP TABLE IF EXISTS res_currency;
