DROP INDEX IF EXISTS idx_res_partner_parent_id;
ALTER TABLE res_partner DROP COLUMN IF EXISTS parent_id;
