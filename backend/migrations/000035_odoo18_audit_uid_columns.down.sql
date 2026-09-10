-- Drop the Odoo authorship columns added by 000035. ir_filters predates this
-- migration and keeps its own create_uid/write_uid.
DO $$
DECLARE
    t text;
BEGIN
    FOR t IN
        SELECT c.table_name
        FROM information_schema.columns c
        WHERE c.table_schema = 'public'
          AND c.column_name = 'create_uid'
          AND c.table_name NOT IN ('ir_filters')
    LOOP
        EXECUTE format('ALTER TABLE %I DROP COLUMN IF EXISTS create_uid', t);
        EXECUTE format('ALTER TABLE %I DROP COLUMN IF EXISTS write_uid', t);
    END LOOP;
END $$;
