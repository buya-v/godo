-- Odoo records who created and who last wrote each record, alongside when:
-- create_uid and write_uid, both many2one to res.users. godo had no equivalent
-- at all, so this adds the columns rather than renaming anything.
--
-- Scope matches migration 000034 exactly: every table that carries create_date,
-- which is every table except security_audit_log and test_module_table. Tables
-- that already have the columns (ir_filters) are skipped.
--
-- ON DELETE SET NULL rather than RESTRICT: authorship is history, and deleting
-- a user should not be blocked by, or cascade into, the records they touched.
DO $$
DECLARE
    t text;
BEGIN
    FOR t IN
        SELECT c.table_name
        FROM information_schema.columns c
        WHERE c.table_schema = 'public'
          AND c.column_name = 'create_date'
          AND c.table_name NOT IN ('security_audit_log', 'test_module_table')
    LOOP
        IF NOT EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_schema = 'public' AND table_name = t AND column_name = 'create_uid'
        ) THEN
            EXECUTE format('ALTER TABLE %I ADD COLUMN create_uid INTEGER', t);
            EXECUTE format(
                'ALTER TABLE %I ADD CONSTRAINT %I FOREIGN KEY (create_uid) REFERENCES res_users(id) ON DELETE SET NULL',
                t, t || '_create_uid_fkey');
        END IF;

        IF NOT EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_schema = 'public' AND table_name = t AND column_name = 'write_uid'
        ) THEN
            EXECUTE format('ALTER TABLE %I ADD COLUMN write_uid INTEGER', t);
            EXECUTE format(
                'ALTER TABLE %I ADD CONSTRAINT %I FOREIGN KEY (write_uid) REFERENCES res_users(id) ON DELETE SET NULL',
                t, t || '_write_uid_fkey');
        END IF;
    END LOOP;
END $$;
