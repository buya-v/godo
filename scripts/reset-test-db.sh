#!/usr/bin/env bash
# Remove accumulated test fixtures from the shared test database.
#
# The fixture helpers used to leak a row on every call; that is fixed, but 98
# hand-rolled `INSERT INTO res_users` statements in test files still do, and
# they use bespoke logins (user1_<ts>, nil_reg_<ts>, m2o_test_<ts>) rather than
# a shared prefix, so they cannot be swept by name. A full suite run leaks about
# 160 users. It accumulates across every run by every developer.
#
# This is not cosmetic. At 46,000 users, 305 leftover test_* tables and 4,684
# ir_model rows, the module installer -- which runs
# `SELECT id FROM ir_model WHERE model LIKE $1` four times per uninstall -- was
# slow enough to push internal/modules past its package timeout, a failure that
# reads as a hang. Clearing it also un-skipped ten tests that had been skipping
# on missing-table guards.
#
# Run it when the suite starts feeling slow, or on a schedule.
#
# Usage: ./scripts/reset-test-db.sh [--dry-run]
set -euo pipefail

container="${TEST_PG_CONTAINER:-godo-postgres-test}"
db="${TEST_PG_DB:-godo_test}"
dry_run=0
[[ "${1:-}" == "--dry-run" ]] && dry_run=1

psql_do() {
  docker exec -i "$container" psql -U godo -d "$db" -v ON_ERROR_STOP=1 -tAc "$1"
}

echo "test database: $db (container $container)"
echo
echo "before:"
psql_do "
  SELECT '  res_users              ' || (SELECT count(*) FROM res_users)
  UNION ALL SELECT '  res_partner            ' || (SELECT count(*) FROM res_partner)
  UNION ALL SELECT '  ir_ui_menu (unowned)   ' || (SELECT count(*) FROM ir_ui_menu m WHERE NOT EXISTS (SELECT 1 FROM ir_model_data d WHERE d.model = 'ir.ui.menu' AND d.res_id = m.id))
  UNION ALL SELECT '  ir_model               ' || (SELECT count(*) FROM ir_model)
  UNION ALL SELECT '  test_* tables          ' || (SELECT count(*) FROM information_schema.tables
                                                   WHERE table_schema='public' AND table_name LIKE 'test\_%')
  UNION ALL SELECT '  size                   ' || pg_size_pretty(pg_database_size('$db'))"

if [[ $dry_run -eq 1 ]]; then
  echo
  echo "--dry-run: nothing was changed."
  exit 0
fi

echo
echo "clearing..."

# Order matters. Dropping a test_* table while ir_module_migration still records
# its migration as applied leaves SchemaManager.CreateSchema convinced the table
# exists, so it skips recreating it and TestSchemaManager fails on a table that
# is genuinely gone. That happened. Clear the bookkeeping FIRST.
psql_do "DELETE FROM ir_module_migration WHERE module_name LIKE 'test%'" >/dev/null

psql_do "
DO \$\$
DECLARE t text;
BEGIN
  FOR t IN SELECT table_name FROM information_schema.tables
           WHERE table_schema='public' AND table_name LIKE 'test\_%'
  LOOP
    EXECUTE format('DROP TABLE IF EXISTS %I CASCADE', t);
  END LOOP;
END \$\$;" >/dev/null

# ACL rows reference ir_model, so they go before the models they point at.
psql_do "DELETE FROM ir_model_access WHERE model_id IN
           (SELECT id FROM ir_model WHERE model LIKE 'test.%' OR model LIKE 'x.%' OR model ~ '[0-9]{10,}')" >/dev/null
psql_do "DELETE FROM ir_rule WHERE model_id IN
           (SELECT id FROM ir_model WHERE model LIKE 'test.%' OR model LIKE 'x.%' OR model ~ '[0-9]{10,}')" >/dev/null
psql_do "DELETE FROM ir_model WHERE model LIKE 'test.%' OR model LIKE 'x.%' OR model ~ '[0-9]{10,}'" >/dev/null

# Views are deliberately NOT pruned by checking ir_model. The test harness
# builds its schema inline and never runs BootstrapModels, so ir_model there
# holds only what tests happen to insert -- a missing row means nothing about
# whether the model exists. Using it as truth here deleted views for perfectly
# real models. Only views for models named like test fixtures are removed.
psql_do "DELETE FROM ir_ui_view
         WHERE model ~ '[0-9]{10,}' OR model LIKE 'test.%' OR model LIKE 'x.%'" >/dev/null

# Menus that no ir_model_data row owns are uninstall leftovers: the data loader
# always creates an external ID for a menu it loads, so an unowned menu is a
# duplicate a broken uninstall left behind, and every reinstall adds another.
# Action-less root menus are the common case. Deleting parent and child in one
# statement is safe: immediate foreign-key checks are evaluated at statement end.
psql_do "DELETE FROM ir_ui_menu m
         WHERE NOT EXISTS (
           SELECT 1 FROM ir_model_data d
           WHERE d.model = 'ir.ui.menu' AND d.res_id = m.id)" >/dev/null

# Fixture users and partners. Every foreign key to res_users is SET NULL (the
# create_uid/write_uid audit columns) or CASCADE (res_groups_users_rel,
# res_users_company_rel), and nothing references res_partner with a blocking
# rule, so these deletes cannot be refused or orphan a row. The admin and test
# logins the suite depends on are kept.
# Superusers are infrastructure, not leaked fixtures. Several tests look one up
# rather than creating it -- memberships_test.go does
# `SELECT id FROM res_users WHERE is_superuser = TRUE` and SKIPS if there is
# none. An earlier version of this script deleted them, and three tests started
# skipping silently: the suite still reported green, with less coverage. Losing
# tests to a cleanup is exactly the failure this script exists to prevent.
psql_do "DELETE FROM res_users
         WHERE login <> 'admin' AND login <> 'test'
           AND is_superuser IS NOT TRUE
           AND (login ~ '[0-9]{10,}' OR login LIKE 'testuser\_%' OR login LIKE 'test\_%')" >/dev/null
psql_do "DELETE FROM res_partner WHERE name ~ '[0-9]{10,}'" >/dev/null

echo
echo "after:"
psql_do "
  SELECT '  res_users              ' || (SELECT count(*) FROM res_users)
  UNION ALL SELECT '  res_partner            ' || (SELECT count(*) FROM res_partner)
  UNION ALL SELECT '  ir_ui_menu (unowned)   ' || (SELECT count(*) FROM ir_ui_menu m WHERE NOT EXISTS (SELECT 1 FROM ir_model_data d WHERE d.model = 'ir.ui.menu' AND d.res_id = m.id))
  UNION ALL SELECT '  ir_model               ' || (SELECT count(*) FROM ir_model)
  UNION ALL SELECT '  test_* tables          ' || (SELECT count(*) FROM information_schema.tables
                                                   WHERE table_schema='public' AND table_name LIKE 'test\_%')
  UNION ALL SELECT '  size                   ' || pg_size_pretty(pg_database_size('$db'))"
echo
echo "The schema itself is untouched: testutil recreates what it needs with"
echo "CREATE TABLE IF NOT EXISTS, and the core tables are left in place."
