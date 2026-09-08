package modules_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestModuleDataLifecycle_InstallUpgradeUninstall drives a throwaway data
// module through the public module lifecycle APIs (Install -> Upgrade ->
// Uninstall) and verifies the Odoo data-lifecycle semantics end to end:
//
//   - install loads module XML data exactly once and registers the external
//     IDs (ir_model_data) that point at the created rows;
//   - an upgrade that bumps the manifest version and changes the XML updates a
//     <data noupdate="0"> record in place (still one row, the ir_model_data
//     mapping keeps pointing at it) and leaves a <data noupdate="1"> record
//     untouched;
//   - uninstall removes the module's data rows for its own (module-scoped)
//     models together with the module's ir_model_data entries and resets the
//     module state to uninstalled;
//   - a reinstall after uninstall recreates the dataset from scratch (stale
//     external IDs would otherwise make the loader treat the old records as
//     still-loaded and silently skip them).
//
// This is the executable slice behind MOD-002's install/upgrade/uninstall
// data-lifecycle acceptance evidence.
func TestModuleDataLifecycle_InstallUpgradeUninstall(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	const moduleName = "xtdl"
	const (
		mutableModel = "xtdl.demo"   // record under <data noupdate="0">
		pinnedModel  = "xtdl.pinned" // record under <data noupdate="1">
	)

	// Wipe state from a previous interrupted run so install is deterministic.
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = $1`, moduleName)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_actions_act_window WHERE res_model = ANY($1)`,
		[]string{mutableModel, pinnedModel})
	_, _ = pool.Exec(ctx, `DELETE FROM ir_module_module WHERE name = $1`, moduleName)

	parentDir := t.TempDir()
	moduleDir := filepath.Join(parentDir, moduleName)
	if err := os.MkdirAll(filepath.Join(moduleDir, "data"), 0o755); err != nil {
		t.Fatalf("create module data dir: %v", err)
	}
	dataFile := filepath.Join(moduleDir, "data", "actions.xml")

	writeManifest := func(version string) {
		t.Helper()
		manifest := map[string]interface{}{
			"name":    "XT Data Lifecycle",
			"version": version,
			"depends": []string{},
			"data":    []string{"data/actions.xml"},
		}
		raw, err := json.Marshal(manifest)
		if err != nil {
			t.Fatalf("marshal manifest: %v", err)
		}
		if err := os.WriteFile(filepath.Join(moduleDir, "__manifest__.json"), raw, 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
	}

	writeData := func(mutableName, pinnedName string) {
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
</odoo>`, mutableName, mutableModel, pinnedName, pinnedModel)
		if err := os.WriteFile(dataFile, []byte(content), 0o644); err != nil {
			t.Fatalf("write data file: %v", err)
		}
	}

	writeManifest("1.0.0")
	writeData("Mutable v1", "Pinned v1")

	discoverer := modules.NewDiscoverer(parentDir)
	if err := discoverer.Discover(); err != nil {
		t.Fatalf("discover temp module: %v", err)
	}
	loader := modules.NewLoader(discoverer, reg, pool)
	installer := modules.NewInstaller(discoverer, loader, pool, reg)
	sm := modules.NewStateManager(pool)

	t.Cleanup(func() {
		ctx := context.Background()
		_ = installer.Uninstall(ctx, moduleName)
		_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = $1`, moduleName)
		_, _ = pool.Exec(ctx, `DELETE FROM ir_actions_act_window WHERE res_model = ANY($1)`,
			[]string{mutableModel, pinnedModel})
		_, _ = pool.Exec(ctx, `DELETE FROM ir_module_module WHERE name = $1`, moduleName)
	})

	// Query helpers.
	countActions := func(model string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM ir_actions_act_window WHERE res_model = $1`, model).Scan(&n); err != nil {
			t.Fatalf("count actions for %s: %v", model, err)
		}
		return n
	}
	actionID := func(model string) int {
		t.Helper()
		var id int
		if err := pool.QueryRow(ctx,
			`SELECT id FROM ir_actions_act_window WHERE res_model = $1`, model).Scan(&id); err != nil {
			t.Fatalf("query action id for %s: %v", model, err)
		}
		return id
	}
	actionName := func(model string) string {
		t.Helper()
		var name string
		if err := pool.QueryRow(ctx,
			`SELECT name FROM ir_actions_act_window WHERE res_model = $1`, model).Scan(&name); err != nil {
			t.Fatalf("query action name for %s: %v", model, err)
		}
		return name
	}
	externalResID := func(name string) int {
		t.Helper()
		var resID int
		if err := pool.QueryRow(ctx,
			`SELECT res_id FROM ir_model_data WHERE module = $1 AND name = $2`,
			moduleName, name).Scan(&resID); err != nil {
			t.Fatalf("query external ID %s.%s: %v", moduleName, name, err)
		}
		return resID
	}
	externalIDCount := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM ir_model_data WHERE module = $1`, moduleName).Scan(&n); err != nil {
			t.Fatalf("count external IDs: %v", err)
		}
		return n
	}
	installedVersion := func() string {
		t.Helper()
		var v string
		if err := pool.QueryRow(ctx,
			`SELECT installed_version FROM ir_module_module WHERE name = $1`, moduleName).Scan(&v); err != nil {
			t.Fatalf("query installed version: %v", err)
		}
		return v
	}

	// ------------------------------------------------------------------
	// Install: each XML record is created exactly once and registered in
	// ir_model_data.
	// ------------------------------------------------------------------
	t.Run("install loads data and registers external IDs", func(t *testing.T) {
		if err := installer.Install(ctx, moduleName); err != nil {
			t.Fatalf("install %s: %v", moduleName, err)
		}
		if got := mustModuleStateT(t, sm, moduleName); got != modules.StateInstalled {
			t.Fatalf("module state = %q, want %q", got, modules.StateInstalled)
		}

		for _, model := range []string{mutableModel, pinnedModel} {
			if got := countActions(model); got != 1 {
				t.Fatalf("after install: action count for %s = %d, want 1", model, got)
			}
		}
		if got := actionName(mutableModel); got != "Mutable v1" {
			t.Fatalf("after install: mutable name = %q, want %q", got, "Mutable v1")
		}
		if got := actionName(pinnedModel); got != "Pinned v1" {
			t.Fatalf("after install: pinned name = %q, want %q", got, "Pinned v1")
		}
		// External IDs must point at the physical rows they created.
		if got := externalResID("action_mutable"); got != actionID(mutableModel) {
			t.Fatalf("external ID action_mutable res_id = %d, want %d", got, actionID(mutableModel))
		}
		if got := externalResID("action_pinned"); got != actionID(pinnedModel) {
			t.Fatalf("external ID action_pinned res_id = %d, want %d", got, actionID(pinnedModel))
		}
		if got := installedVersion(); got != "1.0.0" {
			t.Fatalf("installed version = %q, want %q", got, "1.0.0")
		}
	})

	// ------------------------------------------------------------------
	// Upgrade (version bump + changed XML): noupdate=0 is updated in place,
	// noupdate=1 is preserved, counts stay at one, external-ID targets stay
	// stable, and the installed version is bumped.
	// ------------------------------------------------------------------
	t.Run("upgrade updates noupdate=0 and preserves noupdate=1", func(t *testing.T) {
		mutableRowID := actionID(mutableModel)
		pinnedRowID := actionID(pinnedModel)

		// Bump the manifest version (both on disk and on the cached module so
		// the Installer sees a newer version) and change both record values.
		cached, err := discoverer.GetModule(moduleName)
		if err != nil {
			t.Fatalf("get cached module: %v", err)
		}
		cached.Manifest.Version = "2.0.0"
		writeManifest("2.0.0")
		writeData("Mutable v2", "Pinned v2")

		if err := installer.Upgrade(ctx, moduleName); err != nil {
			t.Fatalf("upgrade %s: %v", moduleName, err)
		}

		// noupdate=0 record was updated in place: still one physical row.
		if got := countActions(mutableModel); got != 1 {
			t.Fatalf("after upgrade: mutable action count = %d, want 1 (no duplicate)", got)
		}
		if got := actionName(mutableModel); got != "Mutable v2" {
			t.Fatalf("after upgrade: mutable name = %q, want %q", got, "Mutable v2")
		}
		if got := actionID(mutableModel); got != mutableRowID {
			t.Fatalf("after upgrade: mutable row id changed from %d to %d", mutableRowID, got)
		}
		if got := externalResID("action_mutable"); got != mutableRowID {
			t.Fatalf("after upgrade: external ID action_mutable res_id = %d, want %d", got, mutableRowID)
		}

		// noupdate=1 record must be left untouched.
		if got := countActions(pinnedModel); got != 1 {
			t.Fatalf("after upgrade: pinned action count = %d, want 1", got)
		}
		if got := actionName(pinnedModel); got != "Pinned v1" {
			t.Fatalf("after upgrade: pinned name = %q, want %q (noupdate must not change)", got, "Pinned v1")
		}
		if got := actionID(pinnedModel); got != pinnedRowID {
			t.Fatalf("after upgrade: pinned row id changed from %d to %d", pinnedRowID, got)
		}

		if got := installedVersion(); got != "2.0.0" {
			t.Fatalf("installed version = %q, want %q", got, "2.0.0")
		}
	})

	// ------------------------------------------------------------------
	// Uninstall: module data rows and external-ID registry entries are
	// removed, module state returns to uninstalled.
	// ------------------------------------------------------------------
	t.Run("uninstall removes data and external-ID registry", func(t *testing.T) {
		if err := installer.Uninstall(ctx, moduleName); err != nil {
			t.Fatalf("uninstall %s: %v", moduleName, err)
		}
		for _, model := range []string{mutableModel, pinnedModel} {
			if got := countActions(model); got != 0 {
				t.Fatalf("after uninstall: action count for %s = %d, want 0", model, got)
			}
		}
		if got := externalIDCount(); got != 0 {
			t.Fatalf("after uninstall: %d ir_model_data rows remain for %s, want 0", got, moduleName)
		}
		if got := mustModuleStateT(t, sm, moduleName); got != modules.StateUninstalled {
			t.Fatalf("module state = %q, want %q", got, modules.StateUninstalled)
		}
	})

	// ------------------------------------------------------------------
	// Reinstall: a fresh install after uninstall must recreate the dataset
	// from scratch. If uninstall had left stale ir_model_data entries
	// behind, the loader would treat them as already-loaded records and
	// fail to recreate the rows (the records no longer exist).
	// ------------------------------------------------------------------
	t.Run("reinstall recreates clean dataset", func(t *testing.T) {
		if err := installer.Install(ctx, moduleName); err != nil {
			t.Fatalf("reinstall %s: %v", moduleName, err)
		}
		for _, model := range []string{mutableModel, pinnedModel} {
			if got := countActions(model); got != 1 {
				t.Fatalf("after reinstall: action count for %s = %d, want 1", model, got)
			}
		}
		// The data file still carries the upgraded values, so both records
		// (pinned included, because this is a brand-new install) take them.
		if got := actionName(mutableModel); got != "Mutable v2" {
			t.Fatalf("after reinstall: mutable name = %q, want %q", got, "Mutable v2")
		}
		if got := actionName(pinnedModel); got != "Pinned v2" {
			t.Fatalf("after reinstall: pinned name = %q, want %q", got, "Pinned v2")
		}
		// External IDs point at the recreated rows.
		if got := externalResID("action_mutable"); got != actionID(mutableModel) {
			t.Fatalf("after reinstall: external ID action_mutable res_id = %d, want %d", got, actionID(mutableModel))
		}
		if got := externalResID("action_pinned"); got != actionID(pinnedModel) {
			t.Fatalf("after reinstall: external ID action_pinned res_id = %d, want %d", got, actionID(pinnedModel))
		}
		if got := mustModuleStateT(t, sm, moduleName); got != modules.StateInstalled {
			t.Fatalf("module state = %q, want %q", got, modules.StateInstalled)
		}
	})
}

func mustModuleStateT(t *testing.T, sm *modules.StateManager, name string) modules.ModuleState {
	t.Helper()
	state, err := sm.GetState(context.Background(), name)
	if err != nil {
		t.Fatalf("get state for %s: %v", name, err)
	}
	return state
}
