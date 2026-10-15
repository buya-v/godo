package modules_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestInstaller_BootstrapsModelsBeforeMigrations is the executable slice for
// MOD-003b. installModule used to run createSchema before BootstrapModuleModels
// and Upgrade never bootstrapped the models a new version added, so a module
// migration that inserts into ir_model_access (or ir_rule) by joining ir_model
// for a model introduced in the same install or upgrade matched no rows and
// silently did nothing. This drives a throwaway module ("xtboot") through the
// public Installer APIs with migrations that do exactly that join and asserts
// the rows appear on a fresh install and on an upgrade that adds a second
// model.
func TestInstaller_BootstrapsModelsBeforeMigrations(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	wipeBootstrapModule(t, ctx, pool)
	t.Cleanup(func() { wipeBootstrapModule(t, ctx, pool) })

	parentDir := writeBootstrapModuleV1(t)
	discoverer := modules.NewDiscoverer(parentDir)
	if err := discoverer.Discover(); err != nil {
		t.Fatalf("discover xtboot module: %v", err)
	}

	// --- install 1.0.0 ------------------------------------------------------
	regV1 := registry.NewRegistry()
	registerBootstrapModel(t, regV1, bootstrapThingModel, bootstrapThingTable, "XT Boot Thing")

	installerV1 := newBootstrapInstaller(t, discoverer, pool, regV1)
	if err := installerV1.Install(ctx, bootstrapModuleName); err != nil {
		t.Fatalf("install %s: %v", bootstrapModuleName, err)
	}

	// The migration joined ir_model for xtboot.thing. Without bootstrapping the
	// model before createSchema the join matches nothing and this row is absent.
	if got := bootstrapAccessCount(ctx, pool, "xtboot.thing.user"); got != 1 {
		t.Fatalf("after install: xtboot.thing.user rows = %d, want 1 (migration joined ir_model before the model was bootstrapped)", got)
	}
	if got := bootstrapModelName(ctx, pool, bootstrapThingModel); got != "XT Boot Thing" {
		t.Fatalf("after install: ir_model name for %s = %q, want %q", bootstrapThingModel, got, "XT Boot Thing")
	}

	// --- upgrade to 2.0.0, adding xtboot.widget ------------------------------
	writeBootstrapModuleV2(t, parentDir)
	bumpBootstrapManifest(t, discoverer, "2.0.0")

	// A model the module already registered keeps its recorded name even when
	// the registry description changes; a new model whose description is
	// already used by another ir_model row is still named by its description
	// (migration 000066 dropped the UNIQUE(name) constraint).
	if _, err := pool.Exec(ctx, `
		INSERT INTO ir_model (model, name, state, create_date, write_date)
		VALUES ($1, $2, 'manual', NOW(), NOW())
		ON CONFLICT (model) DO NOTHING
	`, bootstrapSentinelModel, bootstrapCollisionName); err != nil {
		t.Fatalf("seed colliding ir_model row: %v", err)
	}

	regV2 := registry.NewRegistry()
	registerBootstrapModel(t, regV2, bootstrapThingModel, bootstrapThingTable, "XT Boot Thing Renamed")
	registerBootstrapModel(t, regV2, bootstrapWidgetModel, bootstrapWidgetTable, bootstrapCollisionName)

	installerV2 := newBootstrapInstaller(t, discoverer, pool, regV2)
	if err := installerV2.Upgrade(ctx, bootstrapModuleName); err != nil {
		t.Fatalf("upgrade %s: %v", bootstrapModuleName, err)
	}

	// 000002 joined ir_model for the model this version adds; the join must see
	// xtboot.widget even though it was unknown when the module was installed.
	if got := bootstrapAccessCount(ctx, pool, "xtboot.widget.user"); got != 1 {
		t.Fatalf("after upgrade: xtboot.widget.user rows = %d, want 1 (new migration joined ir_model before the new model was bootstrapped)", got)
	}
	if got := bootstrapModelName(ctx, pool, bootstrapWidgetModel); got != bootstrapCollisionName {
		t.Fatalf("after upgrade: ir_model name for %s = %q, want the description %q (ir_model.name is no longer unique, so a shared description must not be replaced by the technical name)", bootstrapWidgetModel, got, bootstrapCollisionName)
	}
	if got := bootstrapModelName(ctx, pool, bootstrapSentinelModel); got != bootstrapCollisionName {
		t.Fatalf("after upgrade: colliding row name = %q, want %q kept", got, bootstrapCollisionName)
	}
	if got := bootstrapModelName(ctx, pool, bootstrapThingModel); got != "XT Boot Thing" {
		t.Fatalf("after upgrade: ir_model name for %s = %q, want the already-recorded %q", bootstrapThingModel, got, "XT Boot Thing")
	}
}

// --- throwaway module ------------------------------------------------------

const (
	bootstrapModuleName    = "xtboot"
	bootstrapThingModel    = "xtboot.thing"
	bootstrapWidgetModel   = "xtboot.widget"
	bootstrapThingTable    = "xtboot_thing"
	bootstrapWidgetTable   = "xtboot_widget"
	bootstrapSentinelModel = "xtboot.sentinel"
	bootstrapCollisionName = "XT Boot Collision"
)

func writeBootstrapModuleV1(t *testing.T) string {
	t.Helper()
	parentDir := t.TempDir()
	moduleDir := filepath.Join(parentDir, bootstrapModuleName)
	if err := os.MkdirAll(filepath.Join(moduleDir, "migrations"), 0o755); err != nil {
		t.Fatalf("create module dir: %v", err)
	}
	writeBootstrapManifest(t, moduleDir, "1.0.0")
	writeBootstrapMigration(t, moduleDir, "000001_thing",
		fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (id SERIAL PRIMARY KEY, name VARCHAR(100) NOT NULL);", bootstrapThingTable)+"\n"+
			bootstrapAccessSQL("xtboot.thing.user", bootstrapThingModel),
		fmt.Sprintf("DROP TABLE IF EXISTS %s;", bootstrapThingTable))
	return parentDir
}

func writeBootstrapModuleV2(t *testing.T, parentDir string) {
	t.Helper()
	moduleDir := filepath.Join(parentDir, bootstrapModuleName)
	writeBootstrapManifest(t, moduleDir, "2.0.0")
	writeBootstrapMigration(t, moduleDir, "000002_widget",
		fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (id SERIAL PRIMARY KEY, name VARCHAR(100) NOT NULL);", bootstrapWidgetTable)+"\n"+
			bootstrapAccessSQL("xtboot.widget.user", bootstrapWidgetModel),
		fmt.Sprintf("DROP TABLE IF EXISTS %s;", bootstrapWidgetTable))
}

func writeBootstrapManifest(t *testing.T, moduleDir, version string) {
	t.Helper()
	raw, err := json.Marshal(map[string]interface{}{
		"name":    "XT Boot Model Bootstrap",
		"version": version,
		"depends": []string{},
	})
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "__manifest__.json"), raw, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
}

// bootstrapAccessSQL is the shape MAIL-002b's migration 000004 uses: insert an
// ir_model_access row by joining ir_model for the module's own model. The join
// only produces a row when the model is already registered in ir_model.
func bootstrapAccessSQL(accessName, modelName string) string {
	return fmt.Sprintf(`
INSERT INTO ir_model_access (
    name, model_id, group_id,
    perm_read, perm_write, perm_create, perm_unlink,
    active, create_date, write_date
)
SELECT '%s', m.id, NULL, true, true, true, true, true, NOW(), NOW()
FROM ir_model m
WHERE m.model = '%s'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = '%s');`, accessName, modelName, accessName)
}

func writeBootstrapMigration(t *testing.T, moduleDir, stem, upSQL, downSQL string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(moduleDir, "migrations", stem+".up.sql"), []byte(upSQL), 0o644); err != nil {
		t.Fatalf("write %s up: %v", stem, err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "migrations", stem+".down.sql"), []byte(downSQL), 0o644); err != nil {
		t.Fatalf("write %s down: %v", stem, err)
	}
}

func bumpBootstrapManifest(t *testing.T, discoverer *modules.Discoverer, version string) {
	t.Helper()
	module, err := discoverer.GetModule(bootstrapModuleName)
	if err != nil {
		t.Fatalf("get cached module: %v", err)
	}
	module.Manifest.Version = version
}

func registerBootstrapModel(t *testing.T, reg *registry.Registry, name, table, description string) {
	t.Helper()
	if err := reg.Register(registry.NewModel(name, table, description, "", nil)); err != nil {
		t.Fatalf("register %s: %v", name, err)
	}
}

func newBootstrapInstaller(t *testing.T, discoverer *modules.Discoverer, pool *db.Pool, reg *registry.Registry) *modules.Installer {
	t.Helper()
	loader := modules.NewLoader(discoverer, reg, pool)
	return modules.NewInstaller(discoverer, loader, pool, reg)
}

// --- query/cleanup helpers -------------------------------------------------

func wipeBootstrapModule(t *testing.T, ctx context.Context, pool *db.Pool) {
	t.Helper()
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model_access WHERE name LIKE 'xtboot.%'`)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = $1`, bootstrapModuleName)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model WHERE model LIKE 'xtboot.%'`)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_module_migration WHERE module_name = $1`, bootstrapModuleName)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_module_module WHERE name = $1`, bootstrapModuleName)
	_, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS `+bootstrapThingTable+` CASCADE`)
	_, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS `+bootstrapWidgetTable+` CASCADE`)
}

func bootstrapAccessCount(ctx context.Context, pool *db.Pool, name string) int {
	var n int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM ir_model_access WHERE name = $1`, name).Scan(&n)
	return n
}

func bootstrapModelName(ctx context.Context, pool *db.Pool, model string) string {
	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM ir_model WHERE model = $1`, model).Scan(&name); err != nil {
		return "<missing>"
	}
	return name
}
