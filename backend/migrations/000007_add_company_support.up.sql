-- Add company_id to res_partner table for multi-company support
ALTER TABLE res_partner
ADD COLUMN IF NOT EXISTS company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL;

-- Add index for company_id filtering
CREATE INDEX IF NOT EXISTS idx_res_partner_company ON res_partner(company_id);

-- Add company_id to res_users if not already present (it should be, but ensure it)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'res_users' AND column_name = 'company_id'
    ) THEN
        ALTER TABLE res_users
        ADD COLUMN company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL;
        
        CREATE INDEX IF NOT EXISTS idx_res_users_company ON res_users(company_id);
    END IF;
END $$;

-- Update existing records to have a default company (if res_company has records)
-- This sets the first company as default for all existing users/partners
DO $$
DECLARE
    first_company_id INTEGER;
BEGIN
    SELECT id INTO first_company_id FROM res_company ORDER BY id LIMIT 1;
    
    IF first_company_id IS NOT NULL THEN
        -- Set default company for users without company
        UPDATE res_users 
        SET company_id = first_company_id 
        WHERE company_id IS NULL;
        
        -- Set default company for partners without company
        UPDATE res_partner 
        SET company_id = first_company_id 
        WHERE company_id IS NULL;
    END IF;
END $$;

