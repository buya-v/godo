-- ACT-001a: align ir.actions.act_window / ir.actions.server / ir.actions.report
-- with the pinned Odoo 18 reference's field surface.
--
-- The reference was measured read-only first (godo_ref_apps fields_get). It
-- declares no active, auto_refresh or condition on any of the three models,
-- and its ir.actions.report.binding_model_id is a stored many2one to ir.model
-- (godo's binding_model, a name string, is the generational leftover). Three kinds of
-- divergence are treated differently:
--   * dropped, because the reference declares nothing of the kind:
--     act_window.auto_refresh, server.condition and active on all three models.
--     godo's action lookups do filter on active (active_test), but no seeded
--     row sets it false, so removing the field changes neither the set of
--     actions served nor any archive path -- it just removes a column the
--     reference never had.
--   * renamed and retyped: report.binding_model (char model name) becomes
--     report.binding_model_id (many2one ir.model). Each existing string value
--     is resolved to its ir_model row below rather than dropped.
--   * kept and recorded: report.template stays. It holds the report body the
--     engine renders and is a deliberate godo extension (TECH-004) with no
--     reference counterpart; the reference's report_name already exists in
--     godo and holds the template identifier, so the body cannot be folded
--     into it.
--
-- ir.workflow.condition belongs to godo's own workflow engine (TECH-005) and
-- is not touched.

DROP INDEX IF EXISTS idx_ir_actions_act_window_active;
ALTER TABLE ir_actions_act_window DROP COLUMN IF EXISTS auto_refresh;
ALTER TABLE ir_actions_act_window DROP COLUMN IF EXISTS active;

DROP INDEX IF EXISTS idx_ir_actions_server_active;
ALTER TABLE ir_actions_server DROP COLUMN IF EXISTS condition;
ALTER TABLE ir_actions_server DROP COLUMN IF EXISTS active;

ALTER TABLE ir_actions_report ADD COLUMN IF NOT EXISTS binding_model_id INTEGER;

UPDATE ir_actions_report r
SET binding_model_id = m.id
FROM ir_model m
WHERE r.binding_model_id IS NULL
  AND r.binding_model IS NOT NULL
  AND btrim(r.binding_model) <> ''
  AND m.model = btrim(r.binding_model);

COMMENT ON COLUMN ir_actions_report.binding_model_id IS 'Binding Model (ir.actions.report.binding_model_id, many2one ir.model)';

DO $$
BEGIN
    IF to_regclass('ir_model') IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM pg_constraint c
                       JOIN pg_class t ON t.oid = c.conrelid
                       JOIN pg_namespace n ON n.oid = t.relnamespace
                       WHERE c.conname = 'ir_actions_report_binding_model_id_fkey'
                         AND n.nspname = current_schema()) THEN
        ALTER TABLE ir_actions_report ADD CONSTRAINT ir_actions_report_binding_model_id_fkey
            FOREIGN KEY (binding_model_id) REFERENCES ir_model(id) ON DELETE SET NULL;
    END IF;
END $$;

DROP INDEX IF EXISTS idx_ir_actions_report_binding;
CREATE INDEX IF NOT EXISTS idx_ir_actions_report_binding_model_id ON ir_actions_report(binding_model_id);

ALTER TABLE ir_actions_report DROP COLUMN IF EXISTS binding_model;

DROP INDEX IF EXISTS idx_ir_actions_report_active;
ALTER TABLE ir_actions_report DROP COLUMN IF EXISTS active;
