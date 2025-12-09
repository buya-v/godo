-- Remove is_superuser field
DROP INDEX IF EXISTS idx_res_users_is_superuser;
ALTER TABLE res_users DROP COLUMN IF EXISTS is_superuser;

