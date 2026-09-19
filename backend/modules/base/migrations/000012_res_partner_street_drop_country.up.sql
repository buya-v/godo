-- REF-001g: res.partner's `address` char becomes the pinned Odoo 18
-- reference's `street`, and the godo-only `country` char is dropped because the
-- country_id relation added by REF-001d already carries its meaning.
--
-- Data re-measured before migrating on godo_oh, this run's isolated dev
-- database (the shared godo database is read-only off-limits to this run): 11
-- res_partner rows, 0 with a non-null address and 0 with a non-null country.
-- The queued figures (503 rows, 56 non-null address, 56 non-null country, all
-- empty strings) were not re-verified against the shared database, but the
-- conclusion is the same here -- the rename carries no data and the drop
-- discards nothing. The backfill below still runs defensively: any real
-- country name is resolved to its res_country id first, and the migration
-- refuses to drop the column if a real name cannot be resolved, rather than
-- discarding it silently.
--
-- res_partner.address/country are created by core migration 000005, so on a
-- fresh database the address column exists and the rename runs. street2 and
-- zip are reference fields godo does not have; they are coverage expansion,
-- not this cleanup, and are deliberately not added.
--
-- The stored list/form/kanban arches are rewritten in the same slice, the way
-- module migration 000011 rewrote the ir.actions arches, so no existing
-- database keeps an arch naming a dropped column. Fresh installs seed the same
-- arches from the core migrations plus modules/base migrations 000009/000010.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema()
                 AND table_name = 'res_partner' AND column_name = 'address')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema()
                 AND table_name = 'res_partner' AND column_name = 'street') THEN
        ALTER TABLE res_partner RENAME COLUMN address TO street;
    END IF;
END $$;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema()
                 AND table_name = 'res_partner' AND column_name = 'street') THEN
        EXECUTE 'COMMENT ON COLUMN res_partner.street IS ''Street (res.partner.street)''';
    END IF;
END $$;

DO $$
DECLARE
    unresolved integer := 0;
BEGIN
    IF to_regclass('res_country') IS NOT NULL
       AND EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = current_schema()
                     AND table_name = 'res_partner' AND column_name = 'country') THEN
        UPDATE res_partner p
        SET country_id = c.id
        FROM res_country c
        WHERE p.country_id IS NULL
          AND NULLIF(btrim(p.country), '') IS NOT NULL
          AND lower(btrim(c.name)) = lower(btrim(p.country));

        SELECT count(*) INTO unresolved
        FROM res_partner
        WHERE NULLIF(btrim(country), '') IS NOT NULL AND country_id IS NULL;
    END IF;
    IF unresolved > 0 THEN
        RAISE EXCEPTION 'REF-001g: % res_partner row(s) carry a country name that does not resolve to res_country; refusing to drop res_partner.country', unresolved;
    END IF;
END $$;

ALTER TABLE res_partner DROP COLUMN IF EXISTS country;

UPDATE ir_ui_view
SET arch = replace(arch, '<field name="country" optional="hide"/>', ''),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List'
  AND position('<field name="country" optional="hide"/>' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch,
        '<field name="state_id" optional="hide"/>',
        '<field name="state_id" optional="hide"/><field name="street" optional="hide"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List'
  AND position('<field name="street"' in arch) = 0
  AND position('<field name="state_id" optional="hide"/>' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch,
        '<field name="city"/><field name="country_id"/><field name="state_id"/>',
        '<field name="city"/><field name="country_id"/><field name="state_id"/><field name="street"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'form' AND name = 'Partners Form'
  AND position('<field name="street"' in arch) = 0
  AND position('<field name="city"/><field name="country_id"/><field name="state_id"/>' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(replace(arch,
        'record.country.raw_value',
        'record.country_id.raw_value'),
        '<field name="country"/><field name="country_id"/>',
        '<field name="country_id"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'kanban' AND name = 'Partners Kanban'
  AND (position('record.country.raw_value' in arch) > 0
       OR position('<field name="country"/>' in arch) > 0);
