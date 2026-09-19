-- REF-001h: drop the godo-only `active` archive column from ir.attachment
-- and ir.config_parameter. The pinned Odoo 18 reference declares neither
-- (fields_get: ir.attachment has 31 fields with no `active`, ir.config_parameter
-- has 8 with no `active`), so godo's `active` on either table is a generational
-- leftover, not a reference field.
--
-- Load-bearing use measured before dropping, on godo_oh (this run's isolated dev
-- database): both columns exist, both carry 0 rows with active = false, no
-- ir_ui_view and no ir_actions_act_window row names either model's `active`,
-- and the frontend sends no active term for either model. The registry's
-- implicit active_test only hides archived rows, of which there are none, so
-- dropping the column changes nothing that is served. If a row were archived
-- the guard below refuses to drop the column instead of discarding it.
--
-- The stored arch rewrite mirrors module migration 000012: strip any
-- `<field name="active"/>` a stored ir_ui_view might name for these two models,
-- and any `[["active", "=", true]]` act_window domain, before the column goes.
-- Measured on godo_oh there is nothing to rewrite, so this is a defensive no-op
-- rather than a behavioural change.
--
-- The columns are created by core migrations 000018 and 000020, so on a fresh
-- database they exist before this module migration runs and are dropped here
-- too.

DO $$
DECLARE
    archived_attachments integer := 0;
    archived_parameters integer := 0;
BEGIN
    IF to_regclass('ir_attachment') IS NOT NULL
       AND EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = current_schema()
                     AND table_name = 'ir_attachment' AND column_name = 'active') THEN
        EXECUTE 'SELECT count(*) FROM ir_attachment WHERE active IS FALSE' INTO archived_attachments;
    END IF;
    IF to_regclass('ir_config_parameter') IS NOT NULL
       AND EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = current_schema()
                     AND table_name = 'ir_config_parameter' AND column_name = 'active') THEN
        EXECUTE 'SELECT count(*) FROM ir_config_parameter WHERE active IS FALSE' INTO archived_parameters;
    END IF;
    IF archived_attachments > 0 OR archived_parameters > 0 THEN
        RAISE EXCEPTION 'REF-001h: refusing to drop active -- % ir_attachment and % ir_config_parameter row(s) are archived; record the divergence instead of discarding it', archived_attachments, archived_parameters;
    END IF;
END $$;

UPDATE ir_ui_view
SET arch = replace(replace(replace(arch,
        '<field name="active"/>', ''),
        '<field name="active" optional="hide"/>', ''),
        '<field name="active" optional="show"/>', ''),
    write_date = CURRENT_TIMESTAMP
WHERE model IN ('ir.attachment', 'ir.config_parameter')
  AND (position('<field name="active"/>' in arch) > 0
       OR position('<field name="active" optional="hide"/>' in arch) > 0
       OR position('<field name="active" optional="show"/>' in arch) > 0);

UPDATE ir_actions_act_window
SET domain = replace(replace(domain,
        '[["active", "=", true]]', '[]'),
        '["active", "=", true]', ''),
    write_date = CURRENT_TIMESTAMP
WHERE res_model IN ('ir.attachment', 'ir.config_parameter')
  AND domain LIKE '%"active"%';

DROP INDEX IF EXISTS idx_ir_attachment_active;
DROP INDEX IF EXISTS idx_ir_config_parameter_active;
ALTER TABLE ir_attachment DROP COLUMN IF EXISTS active;
ALTER TABLE ir_config_parameter DROP COLUMN IF EXISTS active;
