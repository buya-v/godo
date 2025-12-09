-- Remove performance indexes
DROP INDEX IF EXISTS idx_res_groups_users_rel_uid;
DROP INDEX IF EXISTS idx_res_groups_users_rel_gid;
DROP INDEX IF EXISTS idx_res_groups_users_rel_uid_gid;
DROP INDEX IF EXISTS idx_ir_model_access_model_id;
DROP INDEX IF EXISTS idx_ir_model_access_group_id;
DROP INDEX IF EXISTS idx_ir_model_access_active;
DROP INDEX IF EXISTS idx_ir_model_access_model_group;
DROP INDEX IF EXISTS idx_ir_rule_model_id;
DROP INDEX IF EXISTS idx_ir_rule_active;
DROP INDEX IF EXISTS idx_audit_log_user_action;
DROP INDEX IF EXISTS idx_audit_log_created_at_desc;
DROP INDEX IF EXISTS idx_res_users_is_superuser;
DROP INDEX IF EXISTS idx_res_users_login;
DROP INDEX IF EXISTS idx_res_users_email;

