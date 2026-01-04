-- Actions System
-- This migration creates tables for ir.actions.* models

-- Window Actions Table (ir.actions.act_window)
CREATE TABLE IF NOT EXISTS ir_actions_act_window (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    res_model VARCHAR(255) NOT NULL,
    view_mode VARCHAR(255) DEFAULT 'tree,form',
    domain TEXT, -- JSON domain expression
    context TEXT, -- JSON context
    "limit" INTEGER DEFAULT 80, -- quoted because 'limit' is a reserved word
    target VARCHAR(50) DEFAULT 'current',
    auto_refresh INTEGER DEFAULT 0,
    view_ids TEXT, -- JSON array of view IDs
    view_id INTEGER,
    views TEXT, -- JSON array of [view_id, view_type] pairs
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_actions_act_window_model ON ir_actions_act_window(res_model);
CREATE INDEX idx_ir_actions_act_window_active ON ir_actions_act_window(active);

-- Server Actions Table (ir.actions.server)
CREATE TABLE ir_actions_server (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    model_id INTEGER,
    model_name VARCHAR(255),
    state VARCHAR(50) DEFAULT 'code', -- code, object_create, object_write, object_unlink, etc.
    code TEXT, -- Python code to execute (will be Go code in godo)
    condition TEXT, -- Domain condition
    sequence INTEGER DEFAULT 10,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_actions_server_model ON ir_actions_server(model_name);
CREATE INDEX idx_ir_actions_server_active ON ir_actions_server(active);

-- URL Actions Table (ir.actions.url)
CREATE TABLE ir_actions_url (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    url TEXT NOT NULL,
    target VARCHAR(50) DEFAULT 'new', -- new, self, current
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_actions_url_active ON ir_actions_url(active);

-- Update ir_ui_menu to reference actions properly
-- Change action from VARCHAR(255) to INTEGER to reference ir_actions_act_window.id
-- Note: In Odoo, actions are stored as ir.model.data references, but for simplicity,
-- we'll store the action ID directly. We can extend this later.
ALTER TABLE ir_ui_menu 
    DROP COLUMN IF EXISTS action,
    ADD COLUMN action_id INTEGER,
    ADD COLUMN action_type VARCHAR(50); -- 'window', 'server', 'url'

CREATE INDEX idx_ir_ui_menu_action ON ir_ui_menu(action_id, action_type);

