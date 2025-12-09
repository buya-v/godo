-- Create security audit log table
CREATE TABLE IF NOT EXISTS security_audit_log (
    id SERIAL PRIMARY KEY,
    user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    action VARCHAR(50) NOT NULL,
    model VARCHAR(255),
    record_id INTEGER,
    permission VARCHAR(50),
    result VARCHAR(20) NOT NULL,
    ip_address VARCHAR(45),
    user_agent TEXT,
    details TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes for common queries
CREATE INDEX IF NOT EXISTS idx_audit_log_user_id ON security_audit_log(user_id);
CREATE INDEX IF NOT EXISTS idx_audit_log_action ON security_audit_log(action);
CREATE INDEX IF NOT EXISTS idx_audit_log_model ON security_audit_log(model);
CREATE INDEX IF NOT EXISTS idx_audit_log_created_at ON security_audit_log(created_at);
CREATE INDEX IF NOT EXISTS idx_audit_log_result ON security_audit_log(result);

-- Create composite index for user activity queries
CREATE INDEX IF NOT EXISTS idx_audit_log_user_created ON security_audit_log(user_id, created_at);

