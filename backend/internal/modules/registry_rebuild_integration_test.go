package modules_test

import (
	"context"
	"sort"
	"testing"

	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// assertRegistryDeterministic verifies that the registry is in the deterministic
// state produced by the rebuild hook: List is sorted and a snapshot round-trips
// through Rebuild without error or model loss.
func assertRegistryDeterministic(t *testing.T, reg *registry.Registry) {
	t.Helper()
	if !sort.StringsAreSorted(reg.List()) {
		t.Fatalf("expected registry List to be sorted after rebuild, got %v", reg.List())
	}
	before := reg.Count()
	if err := reg.Rebuild(reg.Snapshot()); err != nil {
		t.Fatalf("snapshot did not round-trip through Rebuild: %v", err)
	}
	if reg.Count() != before {
		t.Fatalf("registry count changed after rebuild round-trip: %d -> %d", before, reg.Count())
	}
}

// TestLifecycle_RegistryRebuildAfterInstallUpgradeUninstall exercises the
// deterministic registry rebuild on each lifecycle transition: install, upgrade,
// and uninstall.
func TestLifecycle_RegistryRebuildAfterInstallUpgradeUninstall(t *testing.T) {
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

	for _, name := range []string{"crm", "product", "base"} {
		_ = installer.Uninstall(ctx, name)
	}

	if err := installer.Install(ctx, "base"); err != nil {
		t.Fatalf("install base: %v", err)
	}
	assertRegistryDeterministic(t, reg)

	if err := installer.Install(ctx, "crm"); err != nil {
		t.Fatalf("install crm: %v", err)
	}
	assertRegistryDeterministic(t, reg)

	if err := installer.Install(ctx, "product"); err != nil {
		t.Fatalf("install product: %v", err)
	}
	assertRegistryDeterministic(t, reg)

	// Seed an older installed version so Upgrade performs a real transition.
	if err := sm.SetState(ctx, "base", modules.StateInstalled, "0.0.0"); err != nil {
		t.Fatalf("seed older base version: %v", err)
	}
	if err := installer.Upgrade(ctx, "base"); err != nil {
		t.Fatalf("upgrade base: %v", err)
	}
	assertRegistryDeterministic(t, reg)

	for _, name := range []string{"crm", "product", "base"} {
		if err := installer.Uninstall(ctx, name); err != nil {
			t.Fatalf("uninstall %s: %v", name, err)
		}
		assertRegistryDeterministic(t, reg)
	}
}
