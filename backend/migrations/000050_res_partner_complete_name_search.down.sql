DROP INDEX IF EXISTS idx_res_partner_complete_name;
ALTER TABLE res_partner DROP COLUMN IF EXISTS complete_name;
ALTER TABLE res_partner DROP COLUMN IF EXISTS ref;
ALTER TABLE res_partner DROP COLUMN IF EXISTS vat;
ALTER TABLE res_partner DROP COLUMN IF EXISTS company_registry;
