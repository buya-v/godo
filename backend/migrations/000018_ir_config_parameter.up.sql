-- System parameters table for runtime configuration
CREATE TABLE IF NOT EXISTS ir_config_parameter (
    id SERIAL PRIMARY KEY,
    key VARCHAR(255) NOT NULL UNIQUE,
    value TEXT,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Index for efficient key lookups
CREATE INDEX IF NOT EXISTS idx_ir_config_parameter_key ON ir_config_parameter(key);
CREATE INDEX IF NOT EXISTS idx_ir_config_parameter_active ON ir_config_parameter(active) WHERE active = TRUE;

COMMENT ON TABLE ir_config_parameter IS 'System configuration parameters';
COMMENT ON COLUMN ir_config_parameter.key IS 'Unique parameter key (e.g., web.base.url)';
COMMENT ON COLUMN ir_config_parameter.value IS 'Parameter value (stored as text)';

-- Insert default system parameters
INSERT INTO ir_config_parameter (key, value, active) VALUES
    ('web.base.url', 'http://localhost:3000', TRUE),
    ('database.uuid', gen_random_uuid()::text, TRUE),
    ('database.create_date', NOW()::text, TRUE),
    ('mail.catchall.domain', '', TRUE),
    ('mail.default.from', 'notifications@localhost', TRUE)
ON CONFLICT (key) DO NOTHING;
