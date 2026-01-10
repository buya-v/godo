-- Add favorites/starred records table
CREATE TABLE IF NOT EXISTS ir_favorite (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES res_users(id) ON DELETE CASCADE,
    res_model VARCHAR(255) NOT NULL,
    res_id INTEGER NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(user_id, res_model, res_id)
);

-- Index for efficient lookups
CREATE INDEX IF NOT EXISTS idx_ir_favorite_user_model ON ir_favorite(user_id, res_model);
CREATE INDEX IF NOT EXISTS idx_ir_favorite_user_model_id ON ir_favorite(user_id, res_model, res_id);

COMMENT ON TABLE ir_favorite IS 'User favorites/starred records';
COMMENT ON COLUMN ir_favorite.user_id IS 'User who starred the record';
COMMENT ON COLUMN ir_favorite.res_model IS 'Model name of the starred record';
COMMENT ON COLUMN ir_favorite.res_id IS 'ID of the starred record';
