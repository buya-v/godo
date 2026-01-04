-- User view customization table for column visibility preferences
-- Stores per-user, per-view settings for optional field visibility

CREATE TABLE IF NOT EXISTS ir_ui_view_custom (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES res_users(id) ON DELETE CASCADE,
    view_id INTEGER NOT NULL REFERENCES ir_ui_view(id) ON DELETE CASCADE,
    visible_fields TEXT,  -- JSON array of visible field names for optional fields
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(user_id, view_id)
);

-- Indexes for efficient lookup
CREATE INDEX IF NOT EXISTS idx_ir_ui_view_custom_user ON ir_ui_view_custom(user_id);
CREATE INDEX IF NOT EXISTS idx_ir_ui_view_custom_view ON ir_ui_view_custom(view_id);

-- Trigger to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_ir_ui_view_custom_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_ir_ui_view_custom_updated_at ON ir_ui_view_custom;
CREATE TRIGGER trigger_ir_ui_view_custom_updated_at
    BEFORE UPDATE ON ir_ui_view_custom
    FOR EACH ROW
    EXECUTE FUNCTION update_ir_ui_view_custom_updated_at();

COMMENT ON TABLE ir_ui_view_custom IS 'User-specific view customizations for column visibility';
COMMENT ON COLUMN ir_ui_view_custom.visible_fields IS 'JSON array of field names that user has chosen to show for optional fields';
