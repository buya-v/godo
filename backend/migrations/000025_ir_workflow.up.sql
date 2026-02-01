-- Workflow System Tables
-- Enables state machine workflows for any model

-- Workflow Definitions
CREATE TABLE IF NOT EXISTS ir_workflow (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    model VARCHAR(128) NOT NULL,  -- Model name (e.g., 'sale.order')
    state_field VARCHAR(64) DEFAULT 'state',  -- Field that holds state
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX idx_ir_workflow_model ON ir_workflow(model) WHERE active = TRUE;
CREATE INDEX idx_ir_workflow_active ON ir_workflow(active);

-- Workflow States
CREATE TABLE IF NOT EXISTS ir_workflow_state (
    id SERIAL PRIMARY KEY,
    workflow_id INTEGER NOT NULL REFERENCES ir_workflow(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,  -- State value (e.g., 'draft', 'confirmed')
    label VARCHAR(255) NOT NULL,  -- Display label
    sequence INTEGER DEFAULT 10,
    description TEXT,
    fold BOOLEAN DEFAULT FALSE,  -- Kanban folding hint
    is_start BOOLEAN DEFAULT FALSE,  -- Initial state for new records
    is_terminal BOOLEAN DEFAULT FALSE,  -- No further transitions allowed
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(workflow_id, name)
);

CREATE INDEX idx_ir_workflow_state_workflow ON ir_workflow_state(workflow_id);
CREATE INDEX idx_ir_workflow_state_sequence ON ir_workflow_state(workflow_id, sequence);

-- Workflow Transitions
CREATE TABLE IF NOT EXISTS ir_workflow_transition (
    id SERIAL PRIMARY KEY,
    workflow_id INTEGER NOT NULL REFERENCES ir_workflow(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,  -- Transition name/label
    from_state_id INTEGER NOT NULL REFERENCES ir_workflow_state(id) ON DELETE CASCADE,
    to_state_id INTEGER NOT NULL REFERENCES ir_workflow_state(id) ON DELETE CASCADE,
    condition TEXT,  -- Domain expression as JSON (e.g., '[["amount", ">", 0]]')
    action_type VARCHAR(50),  -- 'update_fields', 'call_method', 'send_email'
    action_data TEXT,  -- JSON with action parameters
    group_ids INTEGER[],  -- Groups allowed to execute this transition
    sequence INTEGER DEFAULT 10,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(workflow_id, from_state_id, to_state_id)
);

CREATE INDEX idx_ir_workflow_transition_workflow ON ir_workflow_transition(workflow_id);
CREATE INDEX idx_ir_workflow_transition_from ON ir_workflow_transition(from_state_id);
CREATE INDEX idx_ir_workflow_transition_to ON ir_workflow_transition(to_state_id);
CREATE INDEX idx_ir_workflow_transition_active ON ir_workflow_transition(active);

-- Workflow History (audit trail)
CREATE TABLE IF NOT EXISTS ir_workflow_history (
    id SERIAL PRIMARY KEY,
    workflow_id INTEGER NOT NULL REFERENCES ir_workflow(id) ON DELETE CASCADE,
    model VARCHAR(128) NOT NULL,
    record_id INTEGER NOT NULL,  -- ID of record in target model
    from_state VARCHAR(100),
    to_state VARCHAR(100) NOT NULL,
    transition_id INTEGER REFERENCES ir_workflow_transition(id) ON DELETE SET NULL,
    user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    reason TEXT,  -- User comment for transition
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_workflow_history_model_record ON ir_workflow_history(model, record_id);
CREATE INDEX idx_ir_workflow_history_workflow ON ir_workflow_history(workflow_id);
CREATE INDEX idx_ir_workflow_history_user ON ir_workflow_history(user_id);
CREATE INDEX idx_ir_workflow_history_date ON ir_workflow_history(created_at DESC);

-- Comment for documentation
COMMENT ON TABLE ir_workflow IS 'Workflow definitions for state machine management';
COMMENT ON TABLE ir_workflow_state IS 'States within a workflow';
COMMENT ON TABLE ir_workflow_transition IS 'Allowed transitions between states with conditions and actions';
COMMENT ON TABLE ir_workflow_history IS 'Audit trail of state transitions';
