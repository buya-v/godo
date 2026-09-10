-- Revert the Odoo audit-column names to godo's original created_at/updated_at.
DO $$
DECLARE
    t text;
BEGIN
    FOR t IN
        SELECT c.table_name
        FROM information_schema.columns c
        WHERE c.table_schema = 'public'
          AND c.column_name = 'create_date'
          AND NOT EXISTS (
              SELECT 1 FROM information_schema.columns c2
              WHERE c2.table_schema = 'public'
                AND c2.table_name = c.table_name
                AND c2.column_name = 'created_at'
          )
    LOOP
        EXECUTE format('ALTER TABLE %I RENAME COLUMN create_date TO created_at', t);
    END LOOP;

    FOR t IN
        SELECT c.table_name
        FROM information_schema.columns c
        WHERE c.table_schema = 'public'
          AND c.column_name = 'write_date'
          AND NOT EXISTS (
              SELECT 1 FROM information_schema.columns c2
              WHERE c2.table_schema = 'public'
                AND c2.table_name = c.table_name
                AND c2.column_name = 'updated_at'
          )
    LOOP
        EXECUTE format('ALTER TABLE %I RENAME COLUMN write_date TO updated_at', t);
    END LOOP;
END $$;

ALTER INDEX IF EXISTS idx_product_product_create_date RENAME TO idx_product_product_created_at;
ALTER INDEX IF EXISTS idx_product_product_write_date  RENAME TO idx_product_product_updated_at;
ALTER INDEX IF EXISTS idx_res_partner_create_date     RENAME TO idx_res_partner_created_at;
ALTER INDEX IF EXISTS idx_res_partner_write_date      RENAME TO idx_res_partner_updated_at;
ALTER INDEX IF EXISTS idx_res_users_create_date       RENAME TO idx_res_users_created_at;
ALTER INDEX IF EXISTS idx_res_users_write_date        RENAME TO idx_res_users_updated_at;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
               WHERE n.nspname = 'public' AND p.proname = 'update_write_date_column') THEN
        CREATE OR REPLACE FUNCTION update_write_date_column() RETURNS trigger AS $fn$
        BEGIN
            NEW.updated_at = CURRENT_TIMESTAMP;
            RETURN NEW;
        END;
        $fn$ LANGUAGE plpgsql;
        ALTER FUNCTION update_write_date_column() RENAME TO update_updated_at_column;
    END IF;

    IF EXISTS (SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
               WHERE n.nspname = 'public' AND p.proname = 'update_ir_ui_view_custom_write_date') THEN
        CREATE OR REPLACE FUNCTION update_ir_ui_view_custom_write_date() RETURNS trigger AS $fn$
        BEGIN
            NEW.updated_at = CURRENT_TIMESTAMP;
            RETURN NEW;
        END;
        $fn$ LANGUAGE plpgsql;
        ALTER FUNCTION update_ir_ui_view_custom_write_date() RENAME TO update_ir_ui_view_custom_updated_at;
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
          AND t.tgname LIKE '%\_write\_date'
          AND t.tgname <> 'trigger_update_ir_recent_write_date'
    LOOP
        EXECUTE format('ALTER TRIGGER %I ON %I RENAME TO %I',
                       r.tgname, r.relname,
                       left(r.tgname, length(r.tgname) - length('_write_date')) || '_updated_at');
    END LOOP;
END $$;

UPDATE ir_ui_view
SET arch = replace(replace(arch, '<field name="create_date"', '<field name="created_at"'),
                              '<field name="write_date"', '<field name="updated_at"')
WHERE arch LIKE '%<field name="create_date"%' OR arch LIKE '%<field name="write_date"%';
