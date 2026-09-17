-- Reverses 000007: a company no longer stores a default Incoterm.
DROP INDEX IF EXISTS idx_res_company_incoterm;
ALTER TABLE res_company DROP CONSTRAINT IF EXISTS res_company_incoterm_id_fkey;
ALTER TABLE res_company DROP COLUMN IF EXISTS incoterm_id;
