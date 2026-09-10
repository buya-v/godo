-- Cooperative Module Database Schema
-- Version: 1.0.0

-- ==========================================================================
-- coop_cooperative - Main Cooperative Entity
-- ==========================================================================
CREATE TABLE IF NOT EXISTS coop_cooperative (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    registration_number VARCHAR(100),
    type VARCHAR(20) NOT NULL DEFAULT 'primary' CHECK (type IN ('primary', 'joint')),
    date_established DATE,
    address TEXT,
    phone VARCHAR(50),
    email VARCHAR(255),
    website VARCHAR(255),
    active BOOLEAN DEFAULT TRUE,
    parent_cooperative_id INTEGER REFERENCES coop_cooperative(id) ON DELETE SET NULL,
    manager_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX idx_coop_cooperative_type ON coop_cooperative(type);
CREATE INDEX idx_coop_cooperative_active ON coop_cooperative(active);
CREATE INDEX idx_coop_cooperative_parent ON coop_cooperative(parent_cooperative_id);

-- Trigger for write_date
DROP TRIGGER IF EXISTS trigger_coop_cooperative_write_date ON coop_cooperative;
CREATE TRIGGER trigger_coop_cooperative_write_date
    BEFORE UPDATE ON coop_cooperative
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- ==========================================================================
-- coop_member - Membership Records
-- ==========================================================================
CREATE TABLE IF NOT EXISTS coop_member (
    id SERIAL PRIMARY KEY,
    cooperative_id INTEGER NOT NULL REFERENCES coop_cooperative(id) ON DELETE CASCADE,
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    member_cooperative_id INTEGER REFERENCES coop_cooperative(id) ON DELETE SET NULL,
    member_type VARCHAR(20) NOT NULL DEFAULT 'individual' CHECK (member_type IN ('individual', 'cooperative')),
    role VARCHAR(20) NOT NULL DEFAULT 'member' CHECK (role IN ('manager', 'officer', 'member')),
    membership_number VARCHAR(50) UNIQUE,
    date_applied DATE,
    date_joined DATE,
    date_left DATE,
    state VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'pending', 'approved', 'active', 'suspended', 'rejected', 'terminated')),
    exit_reason TEXT,
    notes TEXT,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    -- Constraint: Individual members must have partner_id, cooperative members must have member_cooperative_id
    CONSTRAINT check_member_reference CHECK (
        (member_type = 'individual' AND partner_id IS NOT NULL) OR
        (member_type = 'cooperative' AND member_cooperative_id IS NOT NULL)
    )
);

CREATE INDEX idx_coop_member_cooperative ON coop_member(cooperative_id);
CREATE INDEX idx_coop_member_partner ON coop_member(partner_id);
CREATE INDEX idx_coop_member_member_cooperative ON coop_member(member_cooperative_id);
CREATE INDEX idx_coop_member_state ON coop_member(state);
CREATE INDEX idx_coop_member_role ON coop_member(role);
CREATE INDEX idx_coop_member_type ON coop_member(member_type);

DROP TRIGGER IF EXISTS trigger_coop_member_write_date ON coop_member;
CREATE TRIGGER trigger_coop_member_write_date
    BEFORE UPDATE ON coop_member
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- ==========================================================================
-- coop_position - Governance Positions
-- ==========================================================================
CREATE TABLE IF NOT EXISTS coop_position (
    id SERIAL PRIMARY KEY,
    cooperative_id INTEGER NOT NULL REFERENCES coop_cooperative(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    position_type VARCHAR(20) NOT NULL DEFAULT 'elected' CHECK (position_type IN ('elected', 'appointed')),
    term_months INTEGER DEFAULT 12,
    max_terms INTEGER DEFAULT 0,
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX idx_coop_position_cooperative ON coop_position(cooperative_id);
CREATE INDEX idx_coop_position_active ON coop_position(active);

DROP TRIGGER IF EXISTS trigger_coop_position_write_date ON coop_position;
CREATE TRIGGER trigger_coop_position_write_date
    BEFORE UPDATE ON coop_position
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- ==========================================================================
-- coop_meeting - Meeting Management
-- ==========================================================================
CREATE TABLE IF NOT EXISTS coop_meeting (
    id SERIAL PRIMARY KEY,
    cooperative_id INTEGER NOT NULL REFERENCES coop_cooperative(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    meeting_type VARCHAR(20) NOT NULL DEFAULT 'board' CHECK (meeting_type IN ('agm', 'board', 'committee', 'special')),
    date TIMESTAMP NOT NULL,
    location VARCHAR(255),
    state VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'scheduled', 'in_progress', 'completed', 'cancelled')),
    agenda TEXT,
    minutes TEXT,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX idx_coop_meeting_cooperative ON coop_meeting(cooperative_id);
CREATE INDEX idx_coop_meeting_date ON coop_meeting(date);
CREATE INDEX idx_coop_meeting_state ON coop_meeting(state);
CREATE INDEX idx_coop_meeting_type ON coop_meeting(meeting_type);

DROP TRIGGER IF EXISTS trigger_coop_meeting_write_date ON coop_meeting;
CREATE TRIGGER trigger_coop_meeting_write_date
    BEFORE UPDATE ON coop_meeting
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- Meeting Attendees (Many2Many)
CREATE TABLE IF NOT EXISTS coop_meeting_coop_member_attendee_ids_rel (
    meeting_id INTEGER NOT NULL REFERENCES coop_meeting(id) ON DELETE CASCADE,
    member_id INTEGER NOT NULL REFERENCES coop_member(id) ON DELETE CASCADE,
    PRIMARY KEY (meeting_id, member_id)
);

-- ==========================================================================
-- coop_resolution - Meeting Resolutions
-- ==========================================================================
CREATE TABLE IF NOT EXISTS coop_resolution (
    id SERIAL PRIMARY KEY,
    meeting_id INTEGER NOT NULL REFERENCES coop_meeting(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    resolution_type VARCHAR(20) NOT NULL DEFAULT 'ordinary' CHECK (resolution_type IN ('ordinary', 'special')),
    votes_for INTEGER DEFAULT 0,
    votes_against INTEGER DEFAULT 0,
    votes_abstain INTEGER DEFAULT 0,
    state VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'proposed', 'passed', 'rejected')),
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX idx_coop_resolution_meeting ON coop_resolution(meeting_id);
CREATE INDEX idx_coop_resolution_state ON coop_resolution(state);

DROP TRIGGER IF EXISTS trigger_coop_resolution_write_date ON coop_resolution;
CREATE TRIGGER trigger_coop_resolution_write_date
    BEFORE UPDATE ON coop_resolution
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- ==========================================================================
-- coop_election - Elections
-- ==========================================================================
CREATE TABLE IF NOT EXISTS coop_election (
    id SERIAL PRIMARY KEY,
    cooperative_id INTEGER NOT NULL REFERENCES coop_cooperative(id) ON DELETE CASCADE,
    position_id INTEGER NOT NULL REFERENCES coop_position(id) ON DELETE CASCADE,
    meeting_id INTEGER REFERENCES coop_meeting(id) ON DELETE SET NULL,
    date DATE NOT NULL,
    state VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'nominations', 'voting', 'completed', 'cancelled')),
    winner_id INTEGER REFERENCES coop_member(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX idx_coop_election_cooperative ON coop_election(cooperative_id);
CREATE INDEX idx_coop_election_position ON coop_election(position_id);
CREATE INDEX idx_coop_election_state ON coop_election(state);
CREATE INDEX idx_coop_election_date ON coop_election(date);

DROP TRIGGER IF EXISTS trigger_coop_election_write_date ON coop_election;
CREATE TRIGGER trigger_coop_election_write_date
    BEFORE UPDATE ON coop_election
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- Election Candidates (Many2Many)
CREATE TABLE IF NOT EXISTS coop_election_coop_member_candidate_ids_rel (
    election_id INTEGER NOT NULL REFERENCES coop_election(id) ON DELETE CASCADE,
    member_id INTEGER NOT NULL REFERENCES coop_member(id) ON DELETE CASCADE,
    PRIMARY KEY (election_id, member_id)
);

-- ==========================================================================
-- coop_document - Document Management
-- ==========================================================================
CREATE TABLE IF NOT EXISTS coop_document (
    id SERIAL PRIMARY KEY,
    cooperative_id INTEGER NOT NULL REFERENCES coop_cooperative(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    document_type VARCHAR(20) NOT NULL DEFAULT 'other' CHECK (document_type IN ('bylaw', 'policy', 'certificate', 'minutes', 'report', 'other')),
    file BYTEA,
    filename VARCHAR(255),
    version VARCHAR(50),
    date DATE,
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX idx_coop_document_cooperative ON coop_document(cooperative_id);
CREATE INDEX idx_coop_document_type ON coop_document(document_type);
CREATE INDEX idx_coop_document_active ON coop_document(active);

DROP TRIGGER IF EXISTS trigger_coop_document_write_date ON coop_document;
CREATE TRIGGER trigger_coop_document_write_date
    BEFORE UPDATE ON coop_document
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- ==========================================================================
-- Sequence for membership numbers
-- ==========================================================================
CREATE SEQUENCE IF NOT EXISTS coop_membership_number_seq START 1;

-- Function to generate membership number
CREATE OR REPLACE FUNCTION generate_membership_number()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.membership_number IS NULL THEN
        NEW.membership_number := 'COOP-' || NEW.cooperative_id || '-' || LPAD(nextval('coop_membership_number_seq')::TEXT, 6, '0');
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_coop_member_membership_number ON coop_member;
CREATE TRIGGER trigger_coop_member_membership_number
    BEFORE INSERT ON coop_member
    FOR EACH ROW
    EXECUTE FUNCTION generate_membership_number();
