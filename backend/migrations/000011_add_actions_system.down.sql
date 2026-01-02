-- Rollback Actions System

DROP TABLE IF EXISTS ir_actions_url CASCADE;
DROP TABLE IF EXISTS ir_actions_server CASCADE;
DROP TABLE IF EXISTS ir_actions_act_window CASCADE;

-- Restore ir_ui_menu.action column
ALTER TABLE ir_ui_menu 
    DROP COLUMN IF EXISTS action_id,
    DROP COLUMN IF EXISTS action_type,
    ADD COLUMN action VARCHAR(255);

