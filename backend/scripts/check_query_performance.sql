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

-- 4. Check audit log query (should use index)
EXPLAIN ANALYZE
SELECT *
FROM security_audit_log
WHERE user_id = 1
ORDER BY created_at DESC
LIMIT 10;

-- 5. Check superuser lookup (should use index)
EXPLAIN ANALYZE
SELECT id, login, is_superuser
FROM res_users
WHERE is_superuser = true;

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
    tablename,
    indexname,
    idx_scan as index_scans,
    idx_tup_read as tuples_read,
    idx_tup_fetch as tuples_fetched
FROM pg_stat_user_indexes
WHERE schemaname = 'public'
    AND tablename IN (
        'res_users',
        'res_groups',
        'res_groups_users_rel',
        'ir_model_access',
        'ir_rule',
        'security_audit_log'
    )
ORDER BY idx_scan DESC;

