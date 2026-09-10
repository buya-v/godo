-- CRM Module Tables Migration

-- Create write_date trigger function (if not exists)
CREATE OR REPLACE FUNCTION update_write_date_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.write_date = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- CRM Tags
CREATE TABLE IF NOT EXISTS crm_tag (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    color INTEGER DEFAULT 0,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_crm_tag_name ON crm_tag(name);

DROP TRIGGER IF EXISTS trigger_crm_tag_write_date ON crm_tag;
CREATE TRIGGER trigger_crm_tag_write_date
    BEFORE UPDATE ON crm_tag
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- CRM Lost Reasons
CREATE TABLE IF NOT EXISTS crm_lost_reason (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    active BOOLEAN DEFAULT true,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_crm_lost_reason_name ON crm_lost_reason(name);

DROP TRIGGER IF EXISTS trigger_crm_lost_reason_write_date ON crm_lost_reason;
CREATE TRIGGER trigger_crm_lost_reason_write_date
    BEFORE UPDATE ON crm_lost_reason
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- CRM Sales Teams
CREATE TABLE IF NOT EXISTS crm_team (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    sequence INTEGER DEFAULT 10,
    active BOOLEAN DEFAULT true,
    company_id INTEGER REFERENCES res_company(id),
    user_id INTEGER REFERENCES res_users(id),
    color INTEGER DEFAULT 0,
    alias_email VARCHAR(255),
    invoiced_target DECIMAL(15, 2) DEFAULT 0,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_crm_team_name ON crm_team(name);
CREATE INDEX IF NOT EXISTS idx_crm_team_active ON crm_team(active);
CREATE INDEX IF NOT EXISTS idx_crm_team_user_id ON crm_team(user_id);

DROP TRIGGER IF EXISTS trigger_crm_team_write_date ON crm_team;
CREATE TRIGGER trigger_crm_team_write_date
    BEFORE UPDATE ON crm_team
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- CRM Team Members (Many2many relation)
CREATE TABLE IF NOT EXISTS crm_team_member_rel (
    team_id INTEGER NOT NULL REFERENCES crm_team(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES res_users(id) ON DELETE CASCADE,
    PRIMARY KEY (team_id, user_id)
);

-- CRM Stages
CREATE TABLE IF NOT EXISTS crm_stage (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    sequence INTEGER DEFAULT 10,
    fold BOOLEAN DEFAULT false,
    is_won BOOLEAN DEFAULT false,
    requirements TEXT,
    team_id INTEGER REFERENCES crm_team(id),
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_crm_stage_name ON crm_stage(name);
CREATE INDEX IF NOT EXISTS idx_crm_stage_sequence ON crm_stage(sequence);
CREATE INDEX IF NOT EXISTS idx_crm_stage_team_id ON crm_stage(team_id);

DROP TRIGGER IF EXISTS trigger_crm_stage_write_date ON crm_stage;
CREATE TRIGGER trigger_crm_stage_write_date
    BEFORE UPDATE ON crm_stage
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- CRM Activity Types
CREATE TABLE IF NOT EXISTS crm_activity_type (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    summary VARCHAR(255),
    sequence INTEGER DEFAULT 10,
    active BOOLEAN DEFAULT true,
    delay_count INTEGER DEFAULT 0,
    delay_unit VARCHAR(20) DEFAULT 'days', -- days, weeks, months
    icon VARCHAR(100),
    decoration_type VARCHAR(50), -- warning, danger, success
    category VARCHAR(50), -- default, email, meeting, call, upload
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_crm_activity_type_name ON crm_activity_type(name);
CREATE INDEX IF NOT EXISTS idx_crm_activity_type_active ON crm_activity_type(active);

DROP TRIGGER IF EXISTS trigger_crm_activity_type_write_date ON crm_activity_type;
CREATE TRIGGER trigger_crm_activity_type_write_date
    BEFORE UPDATE ON crm_activity_type
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- CRM Leads/Opportunities
CREATE TABLE IF NOT EXISTS crm_lead (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    type VARCHAR(20) DEFAULT 'lead', -- lead or opportunity
    active BOOLEAN DEFAULT true,
    probability DECIMAL(5, 2) DEFAULT 0,
    expected_revenue DECIMAL(15, 2) DEFAULT 0,
    date_deadline DATE,
    date_closed TIMESTAMP WITH TIME ZONE,
    priority VARCHAR(10) DEFAULT '0', -- 0=low, 1=medium, 2=high, 3=very high
    stage_id INTEGER REFERENCES crm_stage(id),
    team_id INTEGER REFERENCES crm_team(id),
    user_id INTEGER REFERENCES res_users(id),
    partner_id INTEGER REFERENCES res_partner(id),
    company_id INTEGER REFERENCES res_company(id),
    contact_name VARCHAR(255),
    email_from VARCHAR(255),
    phone VARCHAR(100),
    mobile VARCHAR(100),
    street VARCHAR(255),
    city VARCHAR(100),
    state_id INTEGER, -- State/Province (no FK - table doesn't exist yet)
    country_id INTEGER, -- Country (no FK - table doesn't exist yet)
    zip VARCHAR(20),
    website VARCHAR(255),
    description TEXT,
    color INTEGER DEFAULT 0,
    source_id INTEGER, -- Would reference utm.source if exists
    medium_id INTEGER, -- Would reference utm.medium if exists
    campaign_id INTEGER, -- Would reference utm.campaign if exists
    referred VARCHAR(255),
    date_open TIMESTAMP WITH TIME ZONE,
    day_open DECIMAL(10, 2),
    day_close DECIMAL(10, 2),
    lost_reason_id INTEGER REFERENCES crm_lost_reason(id),
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_crm_lead_name ON crm_lead(name);
CREATE INDEX IF NOT EXISTS idx_crm_lead_type ON crm_lead(type);
CREATE INDEX IF NOT EXISTS idx_crm_lead_active ON crm_lead(active);
CREATE INDEX IF NOT EXISTS idx_crm_lead_stage_id ON crm_lead(stage_id);
CREATE INDEX IF NOT EXISTS idx_crm_lead_team_id ON crm_lead(team_id);
CREATE INDEX IF NOT EXISTS idx_crm_lead_user_id ON crm_lead(user_id);
CREATE INDEX IF NOT EXISTS idx_crm_lead_partner_id ON crm_lead(partner_id);
CREATE INDEX IF NOT EXISTS idx_crm_lead_date_deadline ON crm_lead(date_deadline);
CREATE INDEX IF NOT EXISTS idx_crm_lead_probability ON crm_lead(probability);
CREATE INDEX IF NOT EXISTS idx_crm_lead_email_from ON crm_lead(email_from);

DROP TRIGGER IF EXISTS trigger_crm_lead_write_date ON crm_lead;
CREATE TRIGGER trigger_crm_lead_write_date
    BEFORE UPDATE ON crm_lead
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- CRM Lead Tags (Many2many relation)
CREATE TABLE IF NOT EXISTS crm_lead_tag_rel (
    lead_id INTEGER NOT NULL REFERENCES crm_lead(id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES crm_tag(id) ON DELETE CASCADE,
    PRIMARY KEY (lead_id, tag_id)
);

-- CRM Activities
CREATE TABLE IF NOT EXISTS crm_activity (
    id SERIAL PRIMARY KEY,
    summary VARCHAR(255),
    note TEXT,
    date_deadline DATE NOT NULL,
    activity_type_id INTEGER NOT NULL REFERENCES crm_activity_type(id),
    lead_id INTEGER REFERENCES crm_lead(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES res_users(id),
    state VARCHAR(20) DEFAULT 'planned', -- planned, today, overdue, done
    done BOOLEAN DEFAULT false,
    date_done TIMESTAMP WITH TIME ZONE,
    feedback TEXT,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_crm_activity_lead_id ON crm_activity(lead_id);
CREATE INDEX IF NOT EXISTS idx_crm_activity_user_id ON crm_activity(user_id);
CREATE INDEX IF NOT EXISTS idx_crm_activity_date_deadline ON crm_activity(date_deadline);
CREATE INDEX IF NOT EXISTS idx_crm_activity_done ON crm_activity(done);
CREATE INDEX IF NOT EXISTS idx_crm_activity_type_id ON crm_activity(activity_type_id);

DROP TRIGGER IF EXISTS trigger_crm_activity_write_date ON crm_activity;
CREATE TRIGGER trigger_crm_activity_write_date
    BEFORE UPDATE ON crm_activity
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- Insert default stages
INSERT INTO crm_stage (name, sequence, fold, is_won) VALUES
    ('New', 10, false, false),
    ('Qualified', 20, false, false),
    ('Proposition', 30, false, false),
    ('Negotiation', 40, false, false),
    ('Won', 50, true, true),
    ('Lost', 60, true, false)
ON CONFLICT DO NOTHING;

-- Insert default activity types
INSERT INTO crm_activity_type (name, icon, category, delay_count, delay_unit) VALUES
    ('Email', 'email', 'email', 0, 'days'),
    ('Call', 'phone', 'call', 0, 'days'),
    ('Meeting', 'calendar', 'meeting', 1, 'days'),
    ('To-Do', 'check', 'default', 0, 'days'),
    ('Upload Document', 'upload', 'upload', 0, 'days')
ON CONFLICT DO NOTHING;

-- Insert default lost reasons
INSERT INTO crm_lost_reason (name, active) VALUES
    ('Too expensive', true),
    ('We don''t have the features they need', true),
    ('The customer is not interested anymore', true),
    ('The customer went with a competitor', true),
    ('No budget', true),
    ('Other', true)
ON CONFLICT DO NOTHING;

-- Insert default tags
INSERT INTO crm_tag (name, color) VALUES
    ('Urgent', 1),
    ('High Priority', 2),
    ('Follow Up', 3),
    ('Potential', 4),
    ('Enterprise', 5)
ON CONFLICT DO NOTHING;
