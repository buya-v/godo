-- Reverses 000008: a partner no longer carries a country relation. The plain
-- `country` char column is untouched either way.
DROP INDEX IF EXISTS idx_res_partner_country_id;
ALTER TABLE res_partner DROP CONSTRAINT IF EXISTS res_partner_country_id_fkey;
ALTER TABLE res_partner DROP COLUMN IF EXISTS country_id;
