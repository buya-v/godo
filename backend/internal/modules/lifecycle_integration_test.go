package modules_test

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"

	// Register real module models so the installer can bootstrap them into
	// ir_model during Install.
	_ "github.com/buya-v/godo/modules/base"
	_ "github.com/buya-v/godo/modules/crm"
	_ "github.com/buya-v/godo/modules/product"
)

// realModulesDir returns the absolute path to backend/modules regardless of the
// process working directory, so the test is not sensitive to how go test is
// invoked.
func realModulesDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to locate test source file")
	}
	// This file lives in backend/internal/modules; backend/modules is two levels up.
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "modules"))
}

func mustModuleState(t *testing.T, sm *modules.StateManager, name string) modules.ModuleState {
	t.Helper()
	state, err := sm.GetState(context.Background(), name)
	if err != nil {
		t.Fatalf("get state for %s: %v", name, err)
	}
	return state
}

func assertInstalled(t *testing.T, sm *modules.StateManager, names ...string) {
	t.Helper()
	for _, name := range names {
		if got := mustModuleState(t, sm, name); got != modules.StateInstalled {
			t.Fatalf("module %s state = %q, want %q", name, got, modules.StateInstalled)
		}
	}
}

func assertUninstalled(t *testing.T, sm *modules.StateManager, names ...string) {
	t.Helper()
	for _, name := range names {
		if got := mustModuleState(t, sm, name); got != modules.StateUninstalled {
			t.Fatalf("module %s state = %q, want %q", name, got, modules.StateUninstalled)
		}
	}
}

// TestLifecycle_InstallBaseAndSelectedModules exercises the supported lifecycle
// APIs (Install/Uninstall) against the real base, crm, and product modules:
// dependency resolution, idempotent re-install, dependent-protection, and
// ordered uninstall.
func TestLifecycle_InstallBaseAndSelectedModules(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	discoverer := modules.NewDiscoverer(realModulesDir(t))
	if err := discoverer.Discover(); err != nil {
		t.Fatalf("discover real modules: %v", err)
	}
	loader := modules.NewLoader(discoverer, reg, pool)
	installer := modules.NewInstaller(discoverer, loader, pool, reg)
	sm := modules.NewStateManager(pool)

	// Best-effort cleanup from any previous run, in reverse dependency order so
	// dependents are gone before the modules they depend on.
	for _, name := range []string{"crm", "product", "base"} {
		_ = installer.Uninstall(ctx, name)
	}

	// Install base (no dependencies).
	if err := installer.Install(ctx, "base"); err != nil {
		t.Fatalf("install base: %v", err)
	}
	assertInstalled(t, sm, "base")

	// Re-install must be idempotent.
	if err := installer.Install(ctx, "base"); err != nil {
		t.Fatalf("re-install base should be idempotent: %v", err)
	}
	assertInstalled(t, sm, "base")

	// Install crm (depends on base): dependency resolution must leave base installed.
	if err := installer.Install(ctx, "crm"); err != nil {
		t.Fatalf("install crm: %v", err)
	}
	assertInstalled(t, sm, "base", "crm")

	// Install product (depends on base).
	if err := installer.Install(ctx, "product"); err != nil {
		t.Fatalf("install product: %v", err)
	}
	assertInstalled(t, sm, "base", "crm", "product")

	// Uninstalling base while crm/product depend on it must fail.
	if err := installer.Uninstall(ctx, "base"); err == nil {
		t.Fatal("expected uninstall of base to fail while crm/product depend on it")
	}

	// Uninstall in reverse dependency order must succeed.
	for _, name := range []string{"crm", "product", "base"} {
		if err := installer.Uninstall(ctx, name); err != nil {
			t.Fatalf("uninstall %s: %v", name, err)
		}
		assertUninstalled(t, sm, name)
	}
}
