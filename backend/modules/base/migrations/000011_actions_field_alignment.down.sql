-- Reverses 000011: the three action models regain the columns the reference
-- does not declare, and report.binding_model_id is converted back to the
-- legacy binding_model name string resolved through ir_model. The dropped
-- active/auto_refresh/condition values are not recoverable (the up migration
-- removed them), so the re-added columns carry their original defaults.
-- report.template was never touched, so it needs no reversal.

ALTER TABLE ir_actions_act_window ADD COLUMN IF NOT EXISTS active BOOLEAN DEFAULT TRUE;
ALTER TABLE ir_actions_act_window ADD COLUMN IF NOT EXISTS auto_refresh INTEGER DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_ir_actions_act_window_active ON ir_actions_act_window(active);

ALTER TABLE ir_actions_server ADD COLUMN IF NOT EXISTS active BOOLEAN DEFAULT TRUE;
ALTER TABLE ir_actions_server ADD COLUMN IF NOT EXISTS condition TEXT;
CREATE INDEX IF NOT EXISTS idx_ir_actions_server_active ON ir_actions_server(active);

ALTER TABLE ir_actions_report ADD COLUMN IF NOT EXISTS active BOOLEAN DEFAULT TRUE;
CREATE INDEX IF NOT EXISTS idx_ir_actions_report_active ON ir_actions_report(active) WHERE active = TRUE;

ALTER TABLE ir_actions_report ADD COLUMN IF NOT EXISTS binding_model VARCHAR(255);
UPDATE ir_actions_report r
SET binding_model = m.model
FROM ir_model m
WHERE r.binding_model_id IS NOT NULL
  AND m.id = r.binding_model_id;

DROP INDEX IF EXISTS idx_ir_actions_report_binding_model_id;
ALTER TABLE ir_actions_report DROP CONSTRAINT IF EXISTS ir_actions_report_binding_model_id_fkey;
ALTER TABLE ir_actions_report DROP COLUMN IF EXISTS binding_model_id;
CREATE INDEX IF NOT EXISTS idx_ir_actions_report_binding ON ir_actions_report(binding_model, binding_type);
COMMENT ON COLUMN ir_actions_report.binding_model IS 'Model to bind action to';
