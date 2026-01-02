-- Add groups_ids column to ir_ui_menu for menu access control
ALTER TABLE ir_ui_menu ADD COLUMN IF NOT EXISTS groups_ids INTEGER[];

-- Create index for efficient group-based filtering
CREATE INDEX IF NOT EXISTS idx_ir_ui_menu_groups ON ir_ui_menu USING GIN(groups_ids);

