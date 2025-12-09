-- Performance indexes for common queries

-- Index for user groups lookup (already exists but ensure it's there)
CREATE INDEX IF NOT EXISTS idx_res_groups_users_rel_uid ON res_groups_users_rel(uid);
CREATE INDEX IF NOT EXISTS idx_res_groups_users_rel_gid ON res_groups_users_rel(gid);

-- Composite index for user-group lookups
CREATE INDEX IF NOT EXISTS idx_res_groups_users_rel_uid_gid ON res_groups_users_rel(uid, gid);

-- Index for access rights lookups
CREATE INDEX IF NOT EXISTS idx_ir_model_access_model_id ON ir_model_access(model_id);
CREATE INDEX IF NOT EXISTS idx_ir_model_access_group_id ON ir_model_access(group_id);
CREATE INDEX IF NOT EXISTS idx_ir_model_access_active ON ir_model_access(active) WHERE active = true;

-- Composite index for access rights queries
CREATE INDEX IF NOT EXISTS idx_ir_model_access_model_group ON ir_model_access(model_id, group_id) WHERE active = true;

-- Index for record rules
CREATE INDEX IF NOT EXISTS idx_ir_rule_model_id ON ir_rule(model_id);
CREATE INDEX IF NOT EXISTS idx_ir_rule_active ON ir_rule(active) WHERE active = true;

-- Index for audit log queries (only if table exists)
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'security_audit_log') THEN
        CREATE INDEX IF NOT EXISTS idx_audit_log_user_action ON security_audit_log(user_id, action);
        CREATE INDEX IF NOT EXISTS idx_audit_log_created_at_desc ON security_audit_log(created_at DESC);
    END IF;
END $$;

-- Index for superuser lookups (only if column exists)
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'res_users' AND column_name = 'is_superuser') THEN
        CREATE INDEX IF NOT EXISTS idx_res_users_is_superuser ON res_users(is_superuser) WHERE is_superuser = true;
    END IF;
END $$;

-- Index for login lookups (if not exists)
CREATE INDEX IF NOT EXISTS idx_res_users_login ON res_users(login);

-- Index for email lookups
CREATE INDEX IF NOT EXISTS idx_res_users_email ON res_users(email) WHERE email IS NOT NULL;

