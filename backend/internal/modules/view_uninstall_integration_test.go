package modules_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestModuleUninstallRemovesOwnedViews pins the uninstall contract for
// ir.ui.view: a module's views are removed by the ir_model_data rows that
// identify them as the module's own records, together with any view inheriting
// from them, mirroring Odoo's ir.model.data._module_data_uninstall.
//
// The view deliberately lives on a core model (res.partner) rather than a model
// named after the module. The old cleanup deleted views with
// `model LIKE '<module>.%'`, so it could not see this view: uninstall cleared
// its ir_model_data row but left the row itself, and every reinstall inserted
// another list view of the same name at the same priority, so a query that
// resolves a view by name could serve the stale row.
func TestModuleUninstallRemovesOwnedViews(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	const moduleName = "xtmv"
	const (
		viewName  = "xtmv.partner.list"
		viewModel = "res.partner"
		viewType  = "list"
	)

	// Wipe state from a previous interrupted run so install is deterministic.
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = $1`, moduleName)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_ui_view WHERE name = $1`, viewName)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_module_module WHERE name = $1`, moduleName)

	parentDir := t.TempDir()
	moduleDir := filepath.Join(parentDir, moduleName)
	if err := os.MkdirAll(filepath.Join(moduleDir, "data"), 0o755); err != nil {
		t.Fatalf("create module data dir: %v", err)
	}

	manifest := map[string]interface{}{
		"name":    "XT View Uninstall",
		"version": "1.0.0",
		"depends": []string{},
		"data":    []string{"data/views.xml"},
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "__manifest__.json"), raw, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	viewsXML := `<?xml version="1.0" encoding="UTF-8"?>
<odoo>
<data noupdate="0">
    <record id="partner_list" model="ir.ui.view">
        <field name="name">` + viewName + `</field>
        <field name="model">` + viewModel + `</field>
        <field name="type">` + viewType + `</field>
        <field name="arch" type="xml">
            <list string="Partners"><field name="name"/></list>
        </field>
    </record>
</data>
</odoo>`
	if err := os.WriteFile(filepath.Join(moduleDir, "data", "views.xml"), []byte(viewsXML), 0o644); err != nil {
		t.Fatalf("write views.xml: %v", err)
	}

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
		_, _ = pool.Exec(ctx, `DELETE FROM ir_ui_view WHERE name = $1`, viewName)
		_, _ = pool.Exec(ctx, `DELETE FROM ir_module_module WHERE name = $1`, moduleName)
	})

	countViews := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM ir_ui_view WHERE name = $1 AND model = $2 AND type = $3`,
			viewName, viewModel, viewType).Scan(&n); err != nil {
			t.Fatalf("count views: %v", err)
		}
		return n
	}

	// Install: exactly one list view of that name is loaded.
	if err := installer.Install(ctx, moduleName); err != nil {
		t.Fatalf("install %s: %v", moduleName, err)
	}
	if n := countViews(); n != 1 {
		t.Fatalf("after install: %d list views named %s, want 1", n, viewName)
	}
	if got := mustModuleStateT(t, sm, moduleName); got != modules.StateInstalled {
		t.Fatalf("after install: state = %q, want %q", got, modules.StateInstalled)
	}

	// Uninstall: no view the module owned may remain, and no external IDs either.
	if err := installer.Uninstall(ctx, moduleName); err != nil {
		t.Fatalf("uninstall %s: %v", moduleName, err)
	}
	if n := countViews(); n != 0 {
		t.Fatalf("after uninstall: %d list views named %s remain, want 0", n, viewName)
	}
	var externalIDs int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM ir_model_data WHERE module = $1`, moduleName).Scan(&externalIDs); err != nil {
		t.Fatalf("count external IDs: %v", err)
	}
	if externalIDs != 0 {
		t.Fatalf("after uninstall: %d ir_model_data rows remain for %s, want 0", externalIDs, moduleName)
	}

	// Reinstall: exactly one list view of that name, never a duplicate.
	if err := installer.Install(ctx, moduleName); err != nil {
		t.Fatalf("reinstall %s: %v", moduleName, err)
	}
	if n := countViews(); n != 1 {
		t.Fatalf("after reinstall: %d list views named %s, want 1", n, viewName)
	}
}
