-- REF-001d: res.partner.country_id, a real many2one to res.country.
--
-- The pinned Odoo 18 reference stores res.partner.country_id as a stored
-- many2one to res.country (string "Country", required=false) and reads it back
-- as an [id, name] pair. res.country is seeded on both systems (250 rows), so
-- the target model exists and is comparable. godo's res_partner had no
-- country_id column, so a partner could not carry a country relation. The
-- existing plain `country` char column is deliberately left exactly as it is:
-- godo stores a bare string there today and how the two fields relate is a
-- separate, still-open question.
--
-- The column and the index only. res_country is created by the core migration
-- 000037 and base does not depend on it being present, so the foreign key is
-- added only when the table already exists; otherwise the column stays a plain
-- integer, exactly as the reference's FK resolves only once the target exists.
ALTER TABLE res_partner ADD COLUMN IF NOT EXISTS country_id INTEGER;

DO $$
BEGIN
    IF to_regclass('res_country') IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM pg_constraint c
                       JOIN pg_class t ON t.oid = c.conrelid
                       JOIN pg_namespace n ON n.oid = t.relnamespace
                       WHERE c.conname = 'res_partner_country_id_fkey'
                         AND n.nspname = current_schema()) THEN
        ALTER TABLE res_partner ADD CONSTRAINT res_partner_country_id_fkey
            FOREIGN KEY (country_id) REFERENCES res_country(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_res_partner_country_id ON res_partner(country_id);

COMMENT ON COLUMN res_partner.country_id IS 'Country (res.partner.country_id)';
