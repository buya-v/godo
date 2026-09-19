-- Reverses 000012: res.partner.street is renamed back to the legacy `address`
-- char and the godo-only `country` char is re-added empty, and the served
-- res.partner arches name address/country again.
--
-- The up migration may have resolved a real country name into country_id
-- before dropping the column. This reverse leaves country_id exactly as it is
-- (it belongs to REF-001d / migration 000008) rather than copying every
-- country_id name back into `country`, which would duplicate data that was
-- never in the char. Measured before 000012 every non-empty country value was
-- empty, so there is no name to restore here.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema()
                 AND table_name = 'res_partner' AND column_name = 'street')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema()
                 AND table_name = 'res_partner' AND column_name = 'address') THEN
        ALTER TABLE res_partner RENAME COLUMN street TO address;
    END IF;
END $$;

ALTER TABLE res_partner ADD COLUMN IF NOT EXISTS country VARCHAR(100);
CREATE INDEX IF NOT EXISTS idx_res_partner_country ON res_partner(country);

UPDATE ir_ui_view
SET arch = replace(arch, '<field name="street" optional="hide"/>', ''),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List'
  AND position('<field name="street" optional="hide"/>' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch,
        '<field name="state_id" optional="hide"/>',
        '<field name="state_id" optional="hide"/><field name="country" optional="hide"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List'
  AND position('<field name="country" optional="hide"/>' in arch) = 0
  AND position('<field name="state_id" optional="hide"/>' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch, '<field name="street"/>', ''),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'form' AND name = 'Partners Form'
  AND position('<field name="street"/>' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(replace(arch,
        'record.country_id.raw_value',
        'record.country.raw_value'),
        '<field name="country_id"/>',
        '<field name="country"/><field name="country_id"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'kanban' AND name = 'Partners Kanban'
  AND position('<field name="country"/>' in arch) = 0
  AND position('record.country_id.raw_value' in arch) > 0;
