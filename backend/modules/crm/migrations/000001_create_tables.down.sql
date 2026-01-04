-- CRM Module Tables Rollback

-- Drop tables in reverse dependency order
DROP TABLE IF EXISTS crm_activity CASCADE;
DROP TABLE IF EXISTS crm_lead_tag_rel CASCADE;
DROP TABLE IF EXISTS crm_lead CASCADE;
DROP TABLE IF EXISTS crm_activity_type CASCADE;
DROP TABLE IF EXISTS crm_stage CASCADE;
DROP TABLE IF EXISTS crm_team_member_rel CASCADE;
DROP TABLE IF EXISTS crm_team CASCADE;
DROP TABLE IF EXISTS crm_lost_reason CASCADE;
DROP TABLE IF EXISTS crm_tag CASCADE;

-- Drop triggers (already handled by CASCADE, but for completeness)
DROP TRIGGER IF EXISTS trigger_crm_activity_updated_at ON crm_activity;
DROP TRIGGER IF EXISTS trigger_crm_lead_updated_at ON crm_lead;
DROP TRIGGER IF EXISTS trigger_crm_activity_type_updated_at ON crm_activity_type;
DROP TRIGGER IF EXISTS trigger_crm_stage_updated_at ON crm_stage;
DROP TRIGGER IF EXISTS trigger_crm_team_updated_at ON crm_team;
DROP TRIGGER IF EXISTS trigger_crm_lost_reason_updated_at ON crm_lost_reason;
DROP TRIGGER IF EXISTS trigger_crm_tag_updated_at ON crm_tag;

-- Note: We don't drop the update_updated_at_column() function as it may be used by other modules
