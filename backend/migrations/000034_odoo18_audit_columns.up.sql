-- Odoo names its audit columns create_date / write_date, not created_at /
-- updated_at. This renames them across every table that carries them, with
-- two deliberate exceptions:
--
--   security_audit_log  godo-only security infrastructure with no Odoo
--                       counterpart; its rows are written through a Go struct,
--                       not the ORM, so Odoo naming buys nothing.
--   test_module_table   a fixture created by the module-installer tests.
--
-- ir_ui_view, ir_ui_view_custom, ir_model_data and ir_translation are included
-- even though godo has not registered them as ORM models, because they are
-- Odoo models upstream and leaving them behind would split the convention.
--
-- The rename is driven off information_schema rather than a hardcoded list so
-- that it also covers module tables (project_task, crm_lead, ...) which exist
-- only once their module is installed, in whichever order that happened.
DO $$
DECLARE
    t text;
BEGIN
    FOR t IN
        SELECT c.table_name
        FROM information_schema.columns c
        WHERE c.table_schema = 'public'
          AND c.column_name = 'created_at'
          AND c.table_name NOT IN ('security_audit_log', 'test_module_table')
          AND NOT EXISTS (
              SELECT 1 FROM information_schema.columns c2
              WHERE c2.table_schema = 'public'
                AND c2.table_name = c.table_name
                AND c2.column_name = 'create_date'
          )
    LOOP
        EXECUTE format('ALTER TABLE %I RENAME COLUMN created_at TO create_date', t);
    END LOOP;

    FOR t IN
        SELECT c.table_name
        FROM information_schema.columns c
        WHERE c.table_schema = 'public'
          AND c.column_name = 'updated_at'
          AND c.table_name NOT IN ('security_audit_log', 'test_module_table')
          AND NOT EXISTS (
              SELECT 1 FROM information_schema.columns c2
              WHERE c2.table_schema = 'public'
                AND c2.table_name = c.table_name
                AND c2.column_name = 'write_date'
          )
    LOOP
        EXECUTE format('ALTER TABLE %I RENAME COLUMN updated_at TO write_date', t);
    END LOOP;
END $$;

-- Indexes keep working after a column rename, but their names would still
-- advertise the old convention.
ALTER INDEX IF EXISTS idx_product_product_created_at RENAME TO idx_product_product_create_date;
ALTER INDEX IF EXISTS idx_product_product_updated_at RENAME TO idx_product_product_write_date;
ALTER INDEX IF EXISTS idx_res_partner_created_at     RENAME TO idx_res_partner_create_date;
ALTER INDEX IF EXISTS idx_res_partner_updated_at     RENAME TO idx_res_partner_write_date;
ALTER INDEX IF EXISTS idx_res_users_created_at       RENAME TO idx_res_users_create_date;
ALTER INDEX IF EXISTS idx_res_users_updated_at       RENAME TO idx_res_users_write_date;

-- A column rename does NOT rewrite trigger function bodies, so the two
-- functions that assign NEW.updated_at would raise
-- `record "new" has no field "updated_at"` on every UPDATE of the eight tables
-- that use them. Their bodies are replaced and both they and their triggers
-- are renamed; ALTER FUNCTION ... RENAME keeps existing triggers bound by OID,
-- so no trigger has to be dropped and recreated.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
               WHERE n.nspname = 'public' AND p.proname = 'update_updated_at_column') THEN
        CREATE OR REPLACE FUNCTION update_updated_at_column() RETURNS trigger AS $fn$
        BEGIN
            NEW.write_date = CURRENT_TIMESTAMP;
            RETURN NEW;
        END;
        $fn$ LANGUAGE plpgsql;
        ALTER FUNCTION update_updated_at_column() RENAME TO update_write_date_column;
    END IF;

    IF EXISTS (SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
               WHERE n.nspname = 'public' AND p.proname = 'update_ir_ui_view_custom_updated_at') THEN
        CREATE OR REPLACE FUNCTION update_ir_ui_view_custom_updated_at() RETURNS trigger AS $fn$
        BEGIN
            NEW.write_date = CURRENT_TIMESTAMP;
            RETURN NEW;
        END;
        $fn$ LANGUAGE plpgsql;
        ALTER FUNCTION update_ir_ui_view_custom_updated_at() RENAME TO update_ir_ui_view_custom_write_date;
    END IF;
END $$;

DO $$
DECLARE
    r record;
BEGIN
    FOR r IN
        SELECT t.tgname, c.relname
        FROM pg_trigger t
        JOIN pg_class c ON c.oid = t.tgrelid
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE NOT t.tgisinternal
          AND n.nspname = 'public'
          AND t.tgname LIKE '%\_updated_at'
    LOOP
        EXECUTE format('ALTER TRIGGER %I ON %I RENAME TO %I',
                       r.tgname, r.relname,
                       left(r.tgname, length(r.tgname) - length('_updated_at')) || '_write_date');
    END LOOP;
END $$;

-- The seeded list views offer the audit columns as optional columns.
UPDATE ir_ui_view
SET arch = replace(replace(arch, '<field name="created_at"', '<field name="create_date"'),
                              '<field name="updated_at"', '<field name="write_date"')
WHERE arch LIKE '%<field name="created_at"%' OR arch LIKE '%<field name="updated_at"%';
