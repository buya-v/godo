-- Add table for tracking recently viewed records
-- This provides quick access to records users have recently viewed

CREATE TABLE IF NOT EXISTS ir_recent (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES res_users(id) ON DELETE CASCADE,
    model_id VARCHAR(255) NOT NULL,
    res_id INTEGER NOT NULL,
    res_name VARCHAR(255),
    viewed_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT ir_recent_unique_record UNIQUE (user_id, model_id, res_id)
);

-- Index for fast lookup by user
CREATE INDEX IF NOT EXISTS idx_ir_recent_user_id ON ir_recent(user_id);

-- Index for ordering by viewed_at
CREATE INDEX IF NOT EXISTS idx_ir_recent_viewed_at ON ir_recent(viewed_at DESC);

-- Composite index for user + model queries
CREATE INDEX IF NOT EXISTS idx_ir_recent_user_model ON ir_recent(user_id, model_id);

-- Trigger to update write_date on update
CREATE OR REPLACE FUNCTION update_ir_recent_write_date()
RETURNS TRIGGER AS $$
BEGIN
    NEW.write_date = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_update_ir_recent_write_date ON ir_recent;
CREATE TRIGGER trigger_update_ir_recent_write_date
    BEFORE UPDATE ON ir_recent
    FOR EACH ROW
    EXECUTE FUNCTION update_ir_recent_write_date();

-- Comment on table
COMMENT ON TABLE ir_recent IS 'Stores recently viewed records per user for quick access';
COMMENT ON COLUMN ir_recent.model_id IS 'The model name (e.g., res.partner, product.product)';
COMMENT ON COLUMN ir_recent.res_id IS 'The ID of the record that was viewed';
COMMENT ON COLUMN ir_recent.res_name IS 'Cached display name for quick rendering';
COMMENT ON COLUMN ir_recent.viewed_at IS 'When the record was last viewed';
