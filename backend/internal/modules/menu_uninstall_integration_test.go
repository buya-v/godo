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

// TestModuleUninstallRemovesOwnedMenus pins the uninstall contract for
// ir.ui.menu: a module's menus are removed by the ir_model_data rows that
// identify them as the module's own records, together with their descendant
// subtree, mirroring Odoo's ir.model.data._module_data_uninstall.
//
// It exercises the two cases the action-based cleanup misses: a root menu (no
// action) and an action-less submenu hanging from it. Before the fix both
// survived uninstall and every reinstall added another duplicate root.
func TestModuleUninstallRemovesOwnedMenus(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	const moduleName = "xtmu"
	const (
		rootName  = "XT Menu Root"
		childName = "XT Menu Child"
	)

	// Wipe state from a previous interrupted run so install is deterministic.
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = $1`, moduleName)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_ui_menu WHERE name = ANY($1)`,
		[]string{rootName, childName})
	_, _ = pool.Exec(ctx, `DELETE FROM ir_module_module WHERE name = $1`, moduleName)

	parentDir := t.TempDir()
	moduleDir := filepath.Join(parentDir, moduleName)
	if err := os.MkdirAll(filepath.Join(moduleDir, "data"), 0o755); err != nil {
		t.Fatalf("create module data dir: %v", err)
	}

	manifest := map[string]interface{}{
		"name":    "XT Menu Uninstall",
		"version": "1.0.0",
		"depends": []string{},
		"data":    []string{"data/menus.xml"},
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "__manifest__.json"), raw, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	// The root menu carries no action, and neither does the child, so the
	// existing action-based cleanup cannot see either of them.
	menusXML := `<?xml version="1.0" encoding="UTF-8"?>
<odoo>
<data noupdate="0">
    <record id="menu_root" model="ir.ui.menu">
        <field name="name">` + rootName + `</field>
        <field name="sequence">99</field>
        <field name="active">true</field>
    </record>
    <record id="menu_child" model="ir.ui.menu">
        <field name="parent_id" ref="` + moduleName + `.menu_root"/>
        <field name="name">` + childName + `</field>
        <field name="sequence">10</field>
        <field name="active">true</field>
    </record>
</data>
</odoo>`
	if err := os.WriteFile(filepath.Join(moduleDir, "data", "menus.xml"), []byte(menusXML), 0o644); err != nil {
		t.Fatalf("write menus.xml: %v", err)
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
		_, _ = pool.Exec(ctx, `DELETE FROM ir_ui_menu WHERE name = ANY($1)`,
			[]string{rootName, childName})
		_, _ = pool.Exec(ctx, `DELETE FROM ir_module_module WHERE name = $1`, moduleName)
	})

	countMenus := func() (roots, children int) {
		t.Helper()
		if err := pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM ir_ui_menu WHERE name = $1`, rootName).Scan(&roots); err != nil {
			t.Fatalf("count root menus: %v", err)
		}
		if err := pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM ir_ui_menu WHERE name = $1`, childName).Scan(&children); err != nil {
			t.Fatalf("count child menus: %v", err)
		}
		return roots, children
	}

	// Install: the root and its action-less child are loaded.
	if err := installer.Install(ctx, moduleName); err != nil {
		t.Fatalf("install %s: %v", moduleName, err)
	}
	if roots, children := countMenus(); roots != 1 || children != 1 {
		t.Fatalf("after install: root menus = %d, child menus = %d, want 1 and 1", roots, children)
	}
	if got := mustModuleStateT(t, sm, moduleName); got != modules.StateInstalled {
		t.Fatalf("after install: state = %q, want %q", got, modules.StateInstalled)
	}

	// Uninstall: no menu the module owned may remain.
	if err := installer.Uninstall(ctx, moduleName); err != nil {
		t.Fatalf("uninstall %s: %v", moduleName, err)
	}
	if roots, children := countMenus(); roots != 0 || children != 0 {
		t.Fatalf("after uninstall: root menus = %d, child menus = %d, want 0 and 0", roots, children)
	}
	var externalIDs int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM ir_model_data WHERE module = $1`, moduleName).Scan(&externalIDs); err != nil {
		t.Fatalf("count external IDs: %v", err)
	}
	if externalIDs != 0 {
		t.Fatalf("after uninstall: %d ir_model_data rows remain for %s, want 0", externalIDs, moduleName)
	}

	// Reinstall: exactly one root menu of that name, never a duplicate.
	if err := installer.Install(ctx, moduleName); err != nil {
		t.Fatalf("reinstall %s: %v", moduleName, err)
	}
	if roots, children := countMenus(); roots != 1 || children != 1 {
		t.Fatalf("after reinstall: root menus = %d, child menus = %d, want 1 and 1", roots, children)
	}
}
