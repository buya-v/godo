-- Reverses 000013: re-adds the godo-only `active` archive column to
-- ir.attachment and ir_config_parameter with its default and partial index.
--
-- The up migration's arch rewrite removed any `<field name="active"/>` naming
-- these two models and any `[["active", "=", true]]` act_window domain. There
-- were no such stored rows on godo_oh when the up ran (measured: zero
-- ir_ui_view rows for either model, zero matching act_window domains), so there
-- is nothing to restore and no original arch to reconstruct; inventing one here
-- would add fields the reference does not have.

ALTER TABLE ir_attachment ADD COLUMN IF NOT EXISTS active BOOLEAN DEFAULT TRUE;
ALTER TABLE ir_config_parameter ADD COLUMN IF NOT EXISTS active BOOLEAN DEFAULT TRUE;

CREATE INDEX IF NOT EXISTS idx_ir_attachment_active ON ir_attachment(active) WHERE active = TRUE;
CREATE INDEX IF NOT EXISTS idx_ir_config_parameter_active ON ir_config_parameter(active) WHERE active = TRUE;
