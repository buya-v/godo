-- REF-001e: res.partner.state_id, a real many2one to res.country.state.
--
-- The pinned Odoo 18 reference stores res.partner.state_id as a stored
-- many2one to res.country.state (string "State", required=false) and reads it
-- back as an [id, name] pair. The target model and its table already exist in
-- godo (core migration 000037 registers res.country.state and creates
-- res_country_state); core migration 000064 seeds the 1780 states the
-- reference holds, so the relation resolves to the same names once resolved by
-- (country code, state code) rather than by id.
--
-- The legacy plain `country` char and the country_id relation from REF-001d
-- are deliberately left exactly as they are: neither is dropped, renamed or
-- backfilled here.
--
-- The column, the guarded foreign key and the index, plus the list and form
-- arches the core migrations own: VIEW-001 requires every reference arch field
-- godo registers to be named by godo's served arch, and the reference list and
-- form declare state_id (the list hides it by default, the form shows it after
-- country_id). The reference search and kanban arches do not declare state_id,
-- so neither is touched.
ALTER TABLE res_partner ADD COLUMN IF NOT EXISTS state_id INTEGER;

DO $$
BEGIN
    IF to_regclass('res_country_state') IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM pg_constraint c
                       JOIN pg_class t ON t.oid = c.conrelid
                       JOIN pg_namespace n ON n.oid = t.relnamespace
                       WHERE c.conname = 'res_partner_state_id_fkey'
                         AND n.nspname = current_schema()) THEN
        ALTER TABLE res_partner ADD CONSTRAINT res_partner_state_id_fkey
            FOREIGN KEY (state_id) REFERENCES res_country_state(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_res_partner_state_id ON res_partner(state_id);

COMMENT ON COLUMN res_partner.state_id IS 'State (res.partner.state_id)';

UPDATE ir_ui_view
SET arch = replace(arch,
        '<field name="city" optional="show"/><field name="country_id" optional="show"/>',
        '<field name="city" optional="show"/><field name="country_id" optional="show"/><field name="state_id" optional="hide"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List'
  AND position('<field name="state_id"' in arch) = 0
  AND position('<field name="city" optional="show"/><field name="country_id" optional="show"/>' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch,
        '<field name="city"/><field name="country_id"/>',
        '<field name="city"/><field name="country_id"/><field name="state_id"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'form' AND name = 'Partners Form'
  AND position('<field name="state_id"' in arch) = 0
  AND position('<field name="city"/><field name="country_id"/>' in arch) > 0;
