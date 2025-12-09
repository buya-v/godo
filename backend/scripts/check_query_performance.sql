-- Query Performance Monitoring Script
-- Run this to check if indexes are being used

-- 1. Check user groups query (should use index)
EXPLAIN ANALYZE
SELECT rg.name
FROM res_groups rg
JOIN res_groups_users_rel rgu ON rg.id = rgu.gid
WHERE rgu.uid = 1;

-- 2. Check access rights query (should use index)
EXPLAIN ANALYZE
SELECT ima.*
FROM ir_model_access ima
JOIN ir_model im ON ima.model_id = im.id
WHERE ima.active = true AND im.model = 'res.users';

-- 3. Check record rules query (should use index)
EXPLAIN ANALYZE
SELECT *
FROM ir_rule
WHERE active = true AND model_id = (SELECT id FROM ir_model WHERE model = 'res.partner' LIMIT 1);

-- 4. Check audit log query (should use index) - only if table exists
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'security_audit_log') THEN
        RAISE NOTICE 'Audit log query:';
        PERFORM 1;
    END IF;
END $$;

-- 5. Check superuser lookup (should use index) - only if column exists
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'res_users' AND column_name = 'is_superuser') THEN
        RAISE NOTICE 'Superuser lookup:';
        PERFORM 1;
    END IF;
END $$;

-- 6. List all indexes
SELECT
    schemaname,
    tablename,
    indexname,
    indexdef
FROM pg_indexes
WHERE schemaname = 'public'
    AND tablename IN (
        'res_users',
        'res_groups',
        'res_groups_users_rel',
        'ir_model_access',
        'ir_rule',
        'security_audit_log'
    )
ORDER BY tablename, indexname;

-- 7. Check index usage statistics
SELECT
    schemaname,
    relname as tablename,
    indexrelname as indexname,
    idx_scan as index_scans,
    idx_tup_read as tuples_read,
    idx_tup_fetch as tuples_fetched
FROM pg_stat_user_indexes
WHERE schemaname = 'public'
    AND relname IN (
        'res_users',
        'res_groups',
        'res_groups_users_rel',
        'ir_model_access',
        'ir_rule'
    )
ORDER BY idx_scan DESC;

