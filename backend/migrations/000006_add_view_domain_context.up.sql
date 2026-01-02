-- Add domain and context columns to ir_ui_view table
-- These columns store domain filters and context data for views

ALTER TABLE ir_ui_view
ADD COLUMN IF NOT EXISTS domain TEXT,
ADD COLUMN IF NOT EXISTS context TEXT;

-- Add index on domain for faster filtering
CREATE INDEX IF NOT EXISTS idx_ir_ui_view_domain ON ir_ui_view(domain) WHERE domain IS NOT NULL;

