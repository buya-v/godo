-- Drop the tables added by 000037 and the crm_lead constraints that depend on them.
ALTER TABLE crm_lead DROP CONSTRAINT IF EXISTS crm_lead_source_id_fkey;
ALTER TABLE crm_lead DROP CONSTRAINT IF EXISTS crm_lead_medium_id_fkey;
ALTER TABLE crm_lead DROP CONSTRAINT IF EXISTS crm_lead_campaign_id_fkey;
DROP TABLE IF EXISTS utm_campaign;
DROP TABLE IF EXISTS utm_medium;
DROP TABLE IF EXISTS utm_source;
DROP TABLE IF EXISTS res_country_state;
DROP TABLE IF EXISTS res_country;
