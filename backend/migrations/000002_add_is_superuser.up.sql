-- Add is_superuser field to res_users table
ALTER TABLE res_users ADD COLUMN IF NOT EXISTS is_superuser BOOLEAN DEFAULT FALSE;

-- Set existing admin user (login='admin') as superuser
UPDATE res_users SET is_superuser = TRUE WHERE login = 'admin';

-- Create index for superuser lookups
CREATE INDEX IF NOT EXISTS idx_res_users_is_superuser ON res_users(is_superuser) WHERE is_superuser = TRUE;

