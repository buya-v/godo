-- Saved filters (ir.filters equivalent from Odoo)
-- Allows users to save and reuse search criteria

CREATE TABLE IF NOT EXISTS ir_filters (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    model_id VARCHAR(255) NOT NULL,  -- Model name (e.g., 'res.partner')
    domain TEXT,                      -- JSON domain expression
    context TEXT,                     -- JSON context (group_by, etc.)
    sort TEXT,                        -- Sort order
    user_id INTEGER REFERENCES res_users(id) ON DELETE CASCADE,  -- NULL = shared/global
    is_default BOOLEAN DEFAULT FALSE, -- Default filter for user
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id),
    write_uid INTEGER REFERENCES res_users(id)
);

-- Index for efficient lookups
CREATE INDEX IF NOT EXISTS idx_ir_filters_model ON ir_filters(model_id);
CREATE INDEX IF NOT EXISTS idx_ir_filters_user ON ir_filters(user_id);
CREATE INDEX IF NOT EXISTS idx_ir_filters_model_user ON ir_filters(model_id, user_id);

-- Only one default filter per model per user
CREATE UNIQUE INDEX IF NOT EXISTS idx_ir_filters_default_unique
    ON ir_filters(model_id, user_id)
    WHERE is_default = TRUE;

-- Register the model in ir_model
INSERT INTO ir_model (model, name, info, state, transient)
VALUES ('ir.filters', 'Saved Filters', 'User-defined search filters that can be saved and reused', 'base', false)
ON CONFLICT (model) DO NOTHING;

-- Add fields to ir_model_fields
INSERT INTO ir_model_fields (model_id, name, field_description, ttype, required, readonly, store)
SELECT
    (SELECT id FROM ir_model WHERE model = 'ir.filters'),
    field_name,
    field_desc,
    field_type,
    is_required,
    false,
    true
FROM (VALUES
    ('name', 'Filter Name', 'char', true),
    ('model_id', 'Model', 'char', true),
    ('domain', 'Domain', 'text', false),
    ('context', 'Context', 'text', false),
    ('sort', 'Sort Order', 'char', false),
    ('user_id', 'User', 'many2one', false),
    ('is_default', 'Default Filter', 'boolean', false),
    ('active', 'Active', 'boolean', false)
) AS fields(field_name, field_desc, field_type, is_required)
ON CONFLICT (model_id, name) DO NOTHING;

COMMENT ON TABLE ir_filters IS 'Saved search filters for quick access to commonly used searches';
COMMENT ON COLUMN ir_filters.domain IS 'JSON-encoded domain expression for filtering';
COMMENT ON COLUMN ir_filters.context IS 'JSON-encoded context including group_by, etc.';
COMMENT ON COLUMN ir_filters.user_id IS 'Owner of the filter. NULL means global/shared filter';
COMMENT ON COLUMN ir_filters.is_default IS 'If true, this filter is applied by default when opening the view';
