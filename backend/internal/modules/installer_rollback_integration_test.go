package modules_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// The three tests in this file are the executable crash/rollback-recovery
// slice behind MOD-003. Each drives a throwaway module ("xtroll") through the
// public Installer APIs while injecting a failure in the middle of an
// operation and asserts that the whole operation is rolled back atomically,
// then that a retry (after the failure is removed) converges on a clean,
// fully-installed/upgraded/uninstalled state.
//
//   - Install: a post-install hook panics (a mid-operation crash) after the
//     schema and the XML data have been written. The outer transaction must
//     roll back the migration and the data rows; no module row, external ID,
//     or state may survive, and a retry succeeds.
//   - Upgrade: a post-upgrade hook panics after a new migration and the data
//     reload have run. installed_version, schema, and data must stay on the
//     old release; a retry succeeds.
//   - Uninstall: module data removal succeeds first, then the down migration
//     fails mid-execution (modelling a crash inside the destructive phase).
//     All removals must roll back; a retry with a valid down migration
//     completes the uninstall.

const (
	rollbackModuleName   = "xtroll"
	rollbackMutableModel = "xtroll.demo"
	rollbackPinnedModel  = "xtroll.pinned"
	rollbackProbeTable   = "xtroll_probe"
	rollbackProbeColumn  = "probe_tag"
	rollbackDataFilename = "actions.xml"
	rollbackMig0001UpSQL = "CREATE TABLE " + rollbackProbeTable + " (id SERIAL PRIMARY KEY, name VARCHAR(100) NOT NULL);"
	rollbackMig0001Down  = "DROP TABLE IF EXISTS " + rollbackProbeTable + ";"
	rollbackMig0002UpSQL = "ALTER TABLE " + rollbackProbeTable + " ADD COLUMN " + rollbackProbeColumn + " VARCHAR(20);"
	rollbackMig0002Down  = "ALTER TABLE " + rollbackProbeTable + " DROP COLUMN IF EXISTS " + rollbackProbeColumn + ";"
)

// wipeRollbackModule removes every trace a previous (possibly interrupted)
// xtroll run may have left so each scenario starts from a clean slate.
func wipeRollbackModule(t *testing.T, ctx context.Context, pool *db.Pool) {
	t.Helper()
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = $1`, rollbackModuleName)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model_access WHERE model_id IN (SELECT id FROM ir_model WHERE model LIKE $1)`, rollbackModuleName+".%")
	_, _ = pool.Exec(ctx, `DELETE FROM ir_actions_act_window WHERE res_model LIKE $1`, rollbackModuleName+".%")
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model WHERE model LIKE $1`, rollbackModuleName+".%")
	_, _ = pool.Exec(ctx, `DELETE FROM ir_module_migration WHERE module_name = $1`, rollbackModuleName)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_module_module WHERE name = $1`, rollbackModuleName)
	_, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS `+rollbackProbeTable+` CASCADE`)
}

func clearRollbackHooks(t *testing.T) {
	t.Helper()
	modules.RegisterPostInstallHook(rollbackModuleName, nil)
	modules.RegisterPostUpgradeHook(rollbackModuleName, nil)
	modules.RegisterPreUninstallHook(rollbackModuleName, nil)
}

func registerPostInstallHook(t *testing.T, hook func(context.Context) error) {
	t.Helper()
	modules.RegisterPostInstallHook(rollbackModuleName, hook)
	t.Cleanup(func() { modules.RegisterPostInstallHook(rollbackModuleName, nil) })
}

func registerPostUpgradeHook(t *testing.T, hook func(context.Context, string) error) {
	t.Helper()
	modules.RegisterPostUpgradeHook(rollbackModuleName, hook)
	t.Cleanup(func() { modules.RegisterPostUpgradeHook(rollbackModuleName, nil) })
}

// writeRollbackModule materialises the throwaway module on disk and returns
// the parent directory the discoverer should scan.
func writeRollbackModule(t *testing.T, version, mutableName, pinnedName string) string {
	t.Helper()
	parentDir := t.TempDir()
	moduleDir := filepath.Join(parentDir, rollbackModuleName)
	for _, sub := range []string{"data", "migrations"} {
		if err := os.MkdirAll(filepath.Join(moduleDir, sub), 0o755); err != nil {
			t.Fatalf("create module dir %s: %v", sub, err)
		}
	}

	manifest := map[string]interface{}{
		"name":    "XT Rollback Recovery",
		"version": version,
		"depends": []string{},
		"data":    []string{"data/" + rollbackDataFilename},
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "__manifest__.json"), raw, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	// An (empty) post_install.go makes the hook path reachable: RunPostInstall
	// only consults the registered-hook registry when this file exists.
	if err := os.WriteFile(filepath.Join(moduleDir, "post_install.go"), []byte("package xtroll\n"), 0o644); err != nil {
		t.Fatalf("write post_install.go: %v", err)
	}

	content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<odoo>
<data noupdate="0">
    <record id="action_mutable" model="ir.actions.act_window">
        <field name="name">%s</field>
        <field name="res_model">%s</field>
        <field name="view_mode">list,form</field>
        <field name="active">true</field>
    </record>
</data>
<data noupdate="1">
    <record id="action_pinned" model="ir.actions.act_window">
        <field name="name">%s</field>
        <field name="res_model">%s</field>
        <field name="view_mode">list,form</field>
        <field name="active">true</field>
    </record>
</data>
</odoo>`, mutableName, rollbackMutableModel, pinnedName, rollbackPinnedModel)
	if err := os.WriteFile(filepath.Join(moduleDir, "data", rollbackDataFilename), []byte(content), 0o644); err != nil {
		t.Fatalf("write data file: %v", err)
	}

	if err := os.WriteFile(filepath.Join(moduleDir, "migrations", "000001_create_probe.up.sql"), []byte(rollbackMig0001UpSQL), 0o644); err != nil {
		t.Fatalf("write migration 000001 up: %v", err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "migrations", "000001_create_probe.down.sql"), []byte(rollbackMig0001Down), 0o644); err != nil {
		t.Fatalf("write migration 000001 down: %v", err)
	}
	return parentDir
}

func writeRollbackMigration0002(t *testing.T, moduleDir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(moduleDir, "migrations", "000002_add_probe_tag.up.sql"), []byte(rollbackMig0002UpSQL), 0o644); err != nil {
		t.Fatalf("write migration 000002 up: %v", err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "migrations", "000002_add_probe_tag.down.sql"), []byte(rollbackMig0002Down), 0o644); err != nil {
		t.Fatalf("write migration 000002 down: %v", err)
	}
}

func writeRollbackData(t *testing.T, moduleDir, mutableName, pinnedName string) {
	t.Helper()
	content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<odoo>
<data noupdate="0">
    <record id="action_mutable" model="ir.actions.act_window">
        <field name="name">%s</field>
        <field name="res_model">%s</field>
        <field name="view_mode">list,form</field>
        <field name="active">true</field>
    </record>
</data>
<data noupdate="1">
    <record id="action_pinned" model="ir.actions.act_window">
        <field name="name">%s</field>
        <field name="res_model">%s</field>
        <field name="view_mode">list,form</field>
        <field name="active">true</field>
    </record>
</data>
</odoo>`, mutableName, rollbackMutableModel, pinnedName, rollbackPinnedModel)
	if err := os.WriteFile(filepath.Join(moduleDir, "data", rollbackDataFilename), []byte(content), 0o644); err != nil {
		t.Fatalf("rewrite data file: %v", err)
	}
}

func writeManifestVersion(t *testing.T, moduleDir, version string) {
	t.Helper()
	raw, err := json.Marshal(map[string]interface{}{
		"name":    "XT Rollback Recovery",
		"version": version,
		"depends": []string{},
		"data":    []string{"data/" + rollbackDataFilename},
	})
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "__manifest__.json"), raw, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
}

func newRollbackStack(t *testing.T, parentDir string, pool *db.Pool, reg *registry.Registry) (*modules.Installer, *modules.Discoverer) {
	t.Helper()
	discoverer := modules.NewDiscoverer(parentDir)
	if err := discoverer.Discover(); err != nil {
		t.Fatalf("discover xtroll module: %v", err)
	}
	loader := modules.NewLoader(discoverer, reg, pool)
	return modules.NewInstaller(discoverer, loader, pool, reg), discoverer
}

func bumpRollbackManifest(t *testing.T, discoverer *modules.Discoverer, version string) {
	t.Helper()
	module, err := discoverer.GetModule(rollbackModuleName)
	if err != nil {
		t.Fatalf("get cached module: %v", err)
	}
	module.Manifest.Version = version
}

// --- query helpers ---------------------------------------------------------

func rollbackActionCount(ctx context.Context, pool *db.Pool, resModel string) int {
	var n int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM ir_actions_act_window WHERE res_model = $1`, resModel).Scan(&n)
	return n
}

func rollbackActionName(ctx context.Context, pool *db.Pool, resModel string) string {
	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM ir_actions_act_window WHERE res_model = $1`, resModel).Scan(&name); err != nil {
		return "<missing>"
	}
	return name
}

func rollbackExternalIDCount(ctx context.Context, pool *db.Pool) int {
	var n int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM ir_model_data WHERE module = $1`, rollbackModuleName).Scan(&n)
	return n
}

func rollbackMigrationCount(ctx context.Context, pool *db.Pool) int {
	var n int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM ir_module_migration WHERE module_name = $1`, rollbackModuleName).Scan(&n)
	return n
}

func rollbackTableExists(ctx context.Context, pool *db.Pool, table string) bool {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1)`, table).Scan(&exists); err != nil {
		return false
	}
	return exists
}

func rollbackColumnExists(ctx context.Context, pool *db.Pool, table, column string) bool {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2)`, table, column).Scan(&exists); err != nil {
		return false
	}
	return exists
}

func TestInstaller_InstallCrashRollsBackAndRetrySucceeds(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	clearRollbackHooks(t)
	wipeRollbackModule(t, ctx, pool)
	t.Cleanup(func() { clearRollbackHooks(t); wipeRollbackModule(t, ctx, pool) })

	parentDir := writeRollbackModule(t, "1.0.0", "Mutable v1", "Pinned v1")
	installer, _ := newRollbackStack(t, parentDir, pool, reg)
	sm := modules.NewStateManager(pool)

	// Crash the process mid-install: the panic happens in the post-install hook
	// (after the schema migration and the XML data were written, before the
	// module is marked installed).
	registerPostInstallHook(t, func(context.Context) error {
		panic("simulated crash mid-install")
	})

	err := installer.Install(ctx, rollbackModuleName)
	if err == nil {
		t.Fatalf("install with crashing post-install hook succeeded, want error")
	}
	if !strings.Contains(err.Error(), "crashed mid-flight") {
		t.Fatalf("install error = %q, want a 'crashed mid-flight' rollback error", err)
	}

	// Nothing may survive the rollback: no table, no data rows, no external
	// IDs, no migration record, no module row/state.
	if rollbackTableExists(ctx, pool, rollbackProbeTable) {
		t.Fatalf("after crashed install: migration table %s still exists", rollbackProbeTable)
	}
	for _, model := range []string{rollbackMutableModel, rollbackPinnedModel} {
		if got := rollbackActionCount(ctx, pool, model); got != 0 {
			t.Fatalf("after crashed install: action count for %s = %d, want 0", model, got)
		}
	}
	if got := rollbackExternalIDCount(ctx, pool); got != 0 {
		t.Fatalf("after crashed install: %d ir_model_data rows remain, want 0", got)
	}
	if got := rollbackMigrationCount(ctx, pool); got != 0 {
		t.Fatalf("after crashed install: %d migration records remain, want 0", got)
	}
	if got := mustModuleStateT(t, sm, rollbackModuleName); got != modules.StateUninstalled {
		t.Fatalf("after crashed install: module state = %q, want %q", got, modules.StateUninstalled)
	}

	// With the crash removed, a retry install converges on a clean, fully
	// installed module.
	registerPostInstallHook(t, nil)
	if err := installer.Install(ctx, rollbackModuleName); err != nil {
		t.Fatalf("retry install after crash: %v", err)
	}
	if got := mustModuleStateT(t, sm, rollbackModuleName); got != modules.StateInstalled {
		t.Fatalf("after retry install: module state = %q, want %q", got, modules.StateInstalled)
	}
	if !rollbackTableExists(ctx, pool, rollbackProbeTable) {
		t.Fatalf("after retry install: migration table %s is missing", rollbackProbeTable)
	}
	for _, model := range []string{rollbackMutableModel, rollbackPinnedModel} {
		if got := rollbackActionCount(ctx, pool, model); got != 1 {
			t.Fatalf("after retry install: action count for %s = %d, want 1", model, got)
		}
	}
	if got := rollbackExternalIDCount(ctx, pool); got != 2 {
		t.Fatalf("after retry install: %d ir_model_data rows, want 2", got)
	}
}

func TestInstaller_UpgradeCrashRollsBackAndRetrySucceeds(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	clearRollbackHooks(t)
	wipeRollbackModule(t, ctx, pool)
	t.Cleanup(func() { clearRollbackHooks(t); wipeRollbackModule(t, ctx, pool) })

	parentDir := writeRollbackModule(t, "1.0.0", "Mutable v1", "Pinned v1")
	installer, discoverer := newRollbackStack(t, parentDir, pool, reg)
	sm := modules.NewStateManager(pool)

	if err := installer.Install(ctx, rollbackModuleName); err != nil {
		t.Fatalf("baseline install: %v", err)
	}

	// Prepare release 2.0.0: manifest bump, a new migration, and a data change.
	moduleDir := filepath.Join(parentDir, rollbackModuleName)
	writeManifestVersion(t, moduleDir, "2.0.0")
	writeRollbackMigration0002(t, moduleDir)
	writeRollbackData(t, moduleDir, "Mutable v2", "Pinned v2")
	// The discoverer caches the module in memory; bump the cached manifest so
	// the Installer sees 2.0.0 (same pattern as the MOD-002 lifecycle test).
	bumpRollbackManifest(t, discoverer, "2.0.0")

	// Crash the upgrade right after the new schema and data changes applied.
	registerPostUpgradeHook(t, func(context.Context, string) error {
		panic("simulated crash during upgrade")
	})

	if err := installer.Upgrade(ctx, rollbackModuleName); err == nil {
		t.Fatalf("upgrade with crashing post-upgrade hook succeeded, want error")
	} else if !strings.Contains(err.Error(), "crashed mid-flight") {
		t.Fatalf("upgrade error = %q, want a 'crashed mid-flight' rollback error", err)
	}

	// Release 2.0.0 must have been fully rolled back: the version, the schema,
	// and the data all still describe release 1.0.0.
	if got := installedVersionT(t, sm, pool, rollbackModuleName); got != "1.0.0" {
		t.Fatalf("after crashed upgrade: installed_version = %q, want %q", got, "1.0.0")
	}
	if rollbackColumnExists(ctx, pool, rollbackProbeTable, rollbackProbeColumn) {
		t.Fatalf("after crashed upgrade: column %s.%s survived the rollback", rollbackProbeTable, rollbackProbeColumn)
	}
	if got := rollbackActionName(ctx, pool, rollbackMutableModel); got != "Mutable v1" {
		t.Fatalf("after crashed upgrade: mutable action name = %q, want %q (data reload rolled back)", got, "Mutable v1")
	}
	if got := rollbackActionCount(ctx, pool, rollbackMutableModel); got != 1 {
		t.Fatalf("after crashed upgrade: mutable action count = %d, want 1", got)
	}

	// With the crash removed, a retry upgrade converges on release 2.0.0.
	registerPostUpgradeHook(t, nil)
	if err := installer.Upgrade(ctx, rollbackModuleName); err != nil {
		t.Fatalf("retry upgrade after crash: %v", err)
	}
	if got := installedVersionT(t, sm, pool, rollbackModuleName); got != "2.0.0" {
		t.Fatalf("after retry upgrade: installed_version = %q, want %q", got, "2.0.0")
	}
	if !rollbackColumnExists(ctx, pool, rollbackProbeTable, rollbackProbeColumn) {
		t.Fatalf("after retry upgrade: column %s.%s is missing", rollbackProbeTable, rollbackProbeColumn)
	}
	if got := rollbackActionName(ctx, pool, rollbackMutableModel); got != "Mutable v2" {
		t.Fatalf("after retry upgrade: mutable action name = %q, want %q", got, "Mutable v2")
	}
	if got := rollbackActionName(ctx, pool, rollbackPinnedModel); got != "Pinned v1" {
		t.Fatalf("after retry upgrade: pinned action name = %q, want %q (noupdate record preserved)", got, "Pinned v1")
	}
}

func TestInstaller_UninstallFailureRollsBackAndRetrySucceeds(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	clearRollbackHooks(t)
	wipeRollbackModule(t, ctx, pool)
	t.Cleanup(func() { clearRollbackHooks(t); wipeRollbackModule(t, ctx, pool) })

	parentDir := writeRollbackModule(t, "1.0.0", "Mutable v1", "Pinned v1")
	installer, _ := newRollbackStack(t, parentDir, pool, reg)
	sm := modules.NewStateManager(pool)

	if err := installer.Install(ctx, rollbackModuleName); err != nil {
		t.Fatalf("baseline install: %v", err)
	}
	if !rollbackTableExists(ctx, pool, rollbackProbeTable) {
		t.Fatalf("baseline install: migration table %s is missing", rollbackProbeTable)
	}

	// Make the destructive phase crash: the module data removal succeeds first,
	// then the down migration errors mid-execution.
	downPath := filepath.Join(parentDir, rollbackModuleName, "migrations", "000001_create_probe.down.sql")
	if err := os.WriteFile(downPath, []byte("DROP TABLE IF EXISTS "+rollbackProbeTable+"; SELECT * FROM definitely_missing_table_xyz;"), 0o644); err != nil {
		t.Fatalf("write failing down migration: %v", err)
	}

	err := installer.Uninstall(ctx, rollbackModuleName)
	if err == nil {
		t.Fatalf("uninstall with failing down migration succeeded, want error")
	}
	if !strings.Contains(err.Error(), "down migration") {
		t.Fatalf("uninstall error = %q, want a down-migration failure", err)
	}

	// Everything removed before the crash must be restored: module still
	// installed, data rows, external IDs, and the schema table intact.
	if got := mustModuleStateT(t, sm, rollbackModuleName); got != modules.StateInstalled {
		t.Fatalf("after failed uninstall: module state = %q, want %q", got, modules.StateInstalled)
	}
	if !rollbackTableExists(ctx, pool, rollbackProbeTable) {
		t.Fatalf("after failed uninstall: migration table %s was not restored", rollbackProbeTable)
	}
	for _, model := range []string{rollbackMutableModel, rollbackPinnedModel} {
		if got := rollbackActionCount(ctx, pool, model); got != 1 {
			t.Fatalf("after failed uninstall: action count for %s = %d, want 1 (removal rolled back)", model, got)
		}
	}
	if got := rollbackExternalIDCount(ctx, pool); got != 2 {
		t.Fatalf("after failed uninstall: %d ir_model_data rows, want 2 (removal rolled back)", got)
	}

	// Repair the down migration and retry: uninstall now completes.
	if err := os.WriteFile(downPath, []byte(rollbackMig0001Down), 0o644); err != nil {
		t.Fatalf("repair down migration: %v", err)
	}
	if err := installer.Uninstall(ctx, rollbackModuleName); err != nil {
		t.Fatalf("retry uninstall after failure: %v", err)
	}
	if got := mustModuleStateT(t, sm, rollbackModuleName); got != modules.StateUninstalled {
		t.Fatalf("after retry uninstall: module state = %q, want %q", got, modules.StateUninstalled)
	}
	for _, model := range []string{rollbackMutableModel, rollbackPinnedModel} {
		if got := rollbackActionCount(ctx, pool, model); got != 0 {
			t.Fatalf("after retry uninstall: action count for %s = %d, want 0", model, got)
		}
	}
	if got := rollbackExternalIDCount(ctx, pool); got != 0 {
		t.Fatalf("after retry uninstall: %d ir_model_data rows remain, want 0", got)
	}
	if rollbackTableExists(ctx, pool, rollbackProbeTable) {
		t.Fatalf("after retry uninstall: migration table %s still exists", rollbackProbeTable)
	}
}

// installedVersionT reads the module's installed_version from the DB, failing
// the test when the row is missing.
func installedVersionT(t *testing.T, _ *modules.StateManager, pool *db.Pool, moduleName string) string {
	t.Helper()
	var v string
	if err := pool.QueryRow(context.Background(),
		`SELECT installed_version FROM ir_module_module WHERE name = $1`, moduleName).Scan(&v); err != nil {
		t.Fatalf("query installed version for %s: %v", moduleName, err)
	}
	return v
}
