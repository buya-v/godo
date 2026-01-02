-- Field-level access control
-- Allows fine-grained permissions on individual fields

CREATE TABLE IF NOT EXISTS ir_model_fields_access (
    id SERIAL PRIMARY KEY,
    model_id INTEGER NOT NULL REFERENCES ir_model(id) ON DELETE CASCADE,
    field_name VARCHAR(255) NOT NULL,
    group_id INTEGER REFERENCES res_groups(id) ON DELETE CASCADE,
    perm_read BOOLEAN DEFAULT TRUE,
    perm_write BOOLEAN DEFAULT TRUE,
    perm_create BOOLEAN DEFAULT TRUE,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(model_id, field_name, group_id)
);

-- Indexes for performance
CREATE INDEX idx_ir_model_fields_access_model ON ir_model_fields_access(model_id);
CREATE INDEX idx_ir_model_fields_access_group ON ir_model_fields_access(group_id);
CREATE INDEX idx_ir_model_fields_access_model_field ON ir_model_fields_access(model_id, field_name);
CREATE INDEX idx_ir_model_fields_access_active ON ir_model_fields_access(active) WHERE active = TRUE;

-- Comments for documentation
COMMENT ON TABLE ir_model_fields_access IS 'Stores field-level access permissions per user group';
COMMENT ON COLUMN ir_model_fields_access.model_id IS 'Reference to the model';
COMMENT ON COLUMN ir_model_fields_access.field_name IS 'Name of the field';
COMMENT ON COLUMN ir_model_fields_access.group_id IS 'User group (NULL means applies to all users)';
COMMENT ON COLUMN ir_model_fields_access.perm_read IS 'Can read this field';
COMMENT ON COLUMN ir_model_fields_access.perm_write IS 'Can write this field';
COMMENT ON COLUMN ir_model_fields_access.perm_create IS 'Can set this field on create';

