-- Revert migration: 000005_add_partner_company_fields

-- Remove indexes
DROP INDEX IF EXISTS idx_res_partner_city;
DROP INDEX IF EXISTS idx_res_partner_country;
DROP INDEX IF EXISTS idx_res_company_tax_id;

-- Remove fields from res_company
ALTER TABLE res_company
DROP COLUMN IF EXISTS logo,
DROP COLUMN IF EXISTS tax_id,
DROP COLUMN IF EXISTS registration_number;

-- Remove fields from res_partner
ALTER TABLE res_partner
DROP COLUMN IF EXISTS address,
DROP COLUMN IF EXISTS city,
DROP COLUMN IF EXISTS country,
DROP COLUMN IF EXISTS website;

