-- Scheduled actions table
CREATE TABLE IF NOT EXISTS ir_cron (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    model_id INTEGER REFERENCES ir_model(id) ON DELETE SET NULL,
    model_name VARCHAR(255),
    code VARCHAR(255),
    cron_expression VARCHAR(64),
    interval_number INTEGER DEFAULT 1,
    interval_type VARCHAR(32) DEFAULT 'days' CHECK (interval_type IN ('minutes', 'hours', 'days', 'weeks', 'months')),
    numbercall INTEGER DEFAULT -1,
    doall BOOLEAN DEFAULT FALSE,
    nextcall TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    lastcall TIMESTAMP WITH TIME ZONE,
    priority INTEGER DEFAULT 10,
    user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Indexes for efficient scheduling
CREATE INDEX IF NOT EXISTS idx_ir_cron_active ON ir_cron(active) WHERE active = TRUE;
CREATE INDEX IF NOT EXISTS idx_ir_cron_nextcall ON ir_cron(nextcall);
CREATE INDEX IF NOT EXISTS idx_ir_cron_priority ON ir_cron(priority);

COMMENT ON TABLE ir_cron IS 'Scheduled automated actions';
COMMENT ON COLUMN ir_cron.model_name IS 'Name of the model to execute action on';
COMMENT ON COLUMN ir_cron.code IS 'Method name or action code to execute';
COMMENT ON COLUMN ir_cron.cron_expression IS 'Standard cron expression (e.g., "0 0 * * *" for daily at midnight)';
COMMENT ON COLUMN ir_cron.interval_number IS 'Number of intervals between executions';
COMMENT ON COLUMN ir_cron.interval_type IS 'Type of interval: minutes, hours, days, weeks, months';
COMMENT ON COLUMN ir_cron.numbercall IS 'Number of times to execute (-1 = unlimited)';
COMMENT ON COLUMN ir_cron.doall IS 'Execute missed runs when server was down';
COMMENT ON COLUMN ir_cron.nextcall IS 'Next scheduled execution time';
COMMENT ON COLUMN ir_cron.lastcall IS 'Last execution time';
COMMENT ON COLUMN ir_cron.priority IS 'Execution priority (lower = higher priority)';
COMMENT ON COLUMN ir_cron.user_id IS 'User context for execution';

-- Insert sample cron jobs
INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, numbercall, priority, active, nextcall) VALUES
    ('Clean up transient models', 'ir.transient', 'cleanup', 1, 'hours', -1, 5, TRUE, NOW() + INTERVAL '1 hour'),
    ('Process email queue', 'mail.mail', 'send_queue', 5, 'minutes', -1, 10, FALSE, NOW() + INTERVAL '5 minutes'),
    ('Clear expired sessions', 'ir.session', 'cleanup', 1, 'days', -1, 20, FALSE, NOW() + INTERVAL '1 day')
ON CONFLICT DO NOTHING;
