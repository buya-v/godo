-- Initial database schema for godo
-- This migration creates all core tables

-- Enable required extensions
CREATE EXTENSION IF NOT EXISTS "pg_trgm";
CREATE EXTENSION IF NOT EXISTS "unaccent";

-- Core Models Table
CREATE TABLE ir_model (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL UNIQUE,
    model VARCHAR(255) NOT NULL UNIQUE,
    info TEXT,
    state VARCHAR(50) DEFAULT 'manual',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_model_name ON ir_model(name);
CREATE INDEX idx_ir_model_model ON ir_model(model);

-- Model Fields Table
CREATE TABLE ir_model_fields (
    id SERIAL PRIMARY KEY,
    model_id INTEGER NOT NULL REFERENCES ir_model(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    field_description TEXT,
    ttype VARCHAR(50) NOT NULL,
    relation VARCHAR(255),
    required BOOLEAN DEFAULT FALSE,
    readonly BOOLEAN DEFAULT FALSE,
    store BOOLEAN DEFAULT TRUE,
    index VARCHAR(50),
    help TEXT,
    state VARCHAR(50) DEFAULT 'manual',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(model_id, name)
);

CREATE INDEX idx_ir_model_fields_model ON ir_model_fields(model_id);
CREATE INDEX idx_ir_model_fields_name ON ir_model_fields(name);
CREATE INDEX idx_ir_model_fields_ttype ON ir_model_fields(ttype);

-- Users Table
CREATE TABLE res_users (
    id SERIAL PRIMARY KEY,
    login VARCHAR(255) NOT NULL UNIQUE,
    password VARCHAR(255) NOT NULL,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255),
    active BOOLEAN DEFAULT TRUE,
    company_id INTEGER,
    lang VARCHAR(10) DEFAULT 'en_US',
    tz VARCHAR(50),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_res_users_login ON res_users(login);
CREATE INDEX idx_res_users_email ON res_users(email);
CREATE INDEX idx_res_users_company ON res_users(company_id);

-- Companies Table
CREATE TABLE res_company (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255),
    phone VARCHAR(50),
    website VARCHAR(255),
    currency_id INTEGER,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_res_company_name ON res_company(name);

-- Partners Table
CREATE TABLE res_partner (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255),
    phone VARCHAR(50),
    is_company BOOLEAN DEFAULT FALSE,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_res_partner_name ON res_partner(name);
CREATE INDEX idx_res_partner_email ON res_partner(email);
CREATE INDEX idx_res_partner_is_company ON res_partner(is_company);

-- User Groups Table
CREATE TABLE res_groups (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    category_id INTEGER,
    comment TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_res_groups_name ON res_groups(name);

-- User-Group Relations
CREATE TABLE res_groups_users_rel (
    gid INTEGER NOT NULL REFERENCES res_groups(id) ON DELETE CASCADE,
    uid INTEGER NOT NULL REFERENCES res_users(id) ON DELETE CASCADE,
    PRIMARY KEY (gid, uid)
);

CREATE INDEX idx_res_groups_users_rel_gid ON res_groups_users_rel(gid);
CREATE INDEX idx_res_groups_users_rel_uid ON res_groups_users_rel(uid);

-- Access Rights Table
CREATE TABLE ir_model_access (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    model_id INTEGER NOT NULL REFERENCES ir_model(id) ON DELETE CASCADE,
    group_id INTEGER REFERENCES res_groups(id) ON DELETE CASCADE,
    perm_read BOOLEAN DEFAULT FALSE,
    perm_write BOOLEAN DEFAULT FALSE,
    perm_create BOOLEAN DEFAULT FALSE,
    perm_unlink BOOLEAN DEFAULT FALSE,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_model_access_model ON ir_model_access(model_id);
CREATE INDEX idx_ir_model_access_group ON ir_model_access(group_id);

-- Record Rules Table
CREATE TABLE ir_rule (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    model_id INTEGER NOT NULL REFERENCES ir_model(id) ON DELETE CASCADE,
    domain_force TEXT NOT NULL,
    groups INTEGER[],
    active BOOLEAN DEFAULT TRUE,
    global BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_rule_model ON ir_rule(model_id);
CREATE INDEX idx_ir_rule_active ON ir_rule(active);

-- Modules Table
CREATE TABLE IF NOT EXISTS ir_module_module (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL UNIQUE,
    shortdesc VARCHAR(255),
    description TEXT,
    author VARCHAR(255),
    website VARCHAR(255),
    version VARCHAR(50),
    state VARCHAR(50) DEFAULT 'uninstalled',
    installed_version VARCHAR(50),
    latest_version VARCHAR(50),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_ir_module_module_name ON ir_module_module(name);
CREATE INDEX IF NOT EXISTS idx_ir_module_module_state ON ir_module_module(state);

-- Module Dependencies
CREATE TABLE ir_module_dependency (
    id SERIAL PRIMARY KEY,
    module_id INTEGER NOT NULL REFERENCES ir_module_module(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(module_id, name)
);

CREATE INDEX idx_ir_module_dependency_module ON ir_module_dependency(module_id);
CREATE INDEX idx_ir_module_dependency_name ON ir_module_dependency(name);

-- UI Views Table
CREATE TABLE ir_ui_view (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    model VARCHAR(255) NOT NULL,
    type VARCHAR(50) NOT NULL,
    arch TEXT NOT NULL,
    inherit_id INTEGER REFERENCES ir_ui_view(id) ON DELETE CASCADE,
    priority INTEGER DEFAULT 16,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_ui_view_model ON ir_ui_view(model);
CREATE INDEX idx_ir_ui_view_type ON ir_ui_view(type);
CREATE INDEX idx_ir_ui_view_inherit ON ir_ui_view(inherit_id);

-- UI Menus Table
CREATE TABLE ir_ui_menu (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    parent_id INTEGER REFERENCES ir_ui_menu(id) ON DELETE CASCADE,
    action VARCHAR(255),
    sequence INTEGER DEFAULT 10,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_ui_menu_parent ON ir_ui_menu(parent_id);

-- Translations Table
CREATE TABLE ir_translation (
    id SERIAL PRIMARY KEY,
    type VARCHAR(50) NOT NULL,
    name VARCHAR(255) NOT NULL,
    res_id INTEGER,
    lang VARCHAR(10) NOT NULL,
    src TEXT,
    value TEXT,
    state VARCHAR(50) DEFAULT 'to_translate',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_translation_name ON ir_translation(name);
CREATE INDEX idx_ir_translation_lang ON ir_translation(lang);
CREATE INDEX idx_ir_translation_type ON ir_translation(type);
CREATE UNIQUE INDEX idx_ir_translation_unique ON ir_translation(type, name, res_id, lang);

-- Model Data (for external IDs)
CREATE TABLE ir_model_data (
    id SERIAL PRIMARY KEY,
    module VARCHAR(255) NOT NULL,
    name VARCHAR(255) NOT NULL,
    model VARCHAR(255) NOT NULL,
    res_id INTEGER NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(module, name)
);

CREATE INDEX idx_ir_model_data_module ON ir_model_data(module);
CREATE INDEX idx_ir_model_data_model ON ir_model_data(model);
CREATE INDEX idx_ir_model_data_res ON ir_model_data(model, res_id);

-- Sequences (for auto-increment fields)
CREATE TABLE ir_sequence (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL UNIQUE,
    code VARCHAR(255) NOT NULL UNIQUE,
    implementation VARCHAR(50) DEFAULT 'standard',
    number_next INTEGER DEFAULT 1,
    number_increment INTEGER DEFAULT 1,
    padding INTEGER DEFAULT 0,
    prefix VARCHAR(50),
    suffix VARCHAR(50),
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_ir_sequence_code ON ir_sequence(code);

-- Add foreign key for company_id in res_users
ALTER TABLE res_users 
ADD CONSTRAINT fk_res_users_company 
FOREIGN KEY (company_id) REFERENCES res_company(id) ON DELETE SET NULL;
