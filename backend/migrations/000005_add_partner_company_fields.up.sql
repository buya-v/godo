-- Add new fields to res_partner and res_company tables
-- Migration: 000005_add_partner_company_fields

-- Add fields to res_partner
ALTER TABLE res_partner
ADD COLUMN IF NOT EXISTS address VARCHAR(255),
ADD COLUMN IF NOT EXISTS city VARCHAR(100),
ADD COLUMN IF NOT EXISTS country VARCHAR(100),
ADD COLUMN IF NOT EXISTS website VARCHAR(255);

-- Add fields to res_company
ALTER TABLE res_company
ADD COLUMN IF NOT EXISTS logo VARCHAR(255),
ADD COLUMN IF NOT EXISTS tax_id VARCHAR(50),
ADD COLUMN IF NOT EXISTS registration_number VARCHAR(50);

-- Add indexes for frequently queried fields
CREATE INDEX IF NOT EXISTS idx_res_partner_city ON res_partner(city);
CREATE INDEX IF NOT EXISTS idx_res_partner_country ON res_partner(country);
CREATE INDEX IF NOT EXISTS idx_res_company_tax_id ON res_company(tax_id);

