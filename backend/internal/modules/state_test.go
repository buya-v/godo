package modules

import (
	"context"
	"testing"

	"godo/internal/testutil"
)

func TestStateManager_GetState(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	sm := NewStateManager(pool)

	// Test getting state for non-existent module
	state, err := sm.GetState(ctx, "nonexistent_module")
	if err != nil {
		t.Fatalf("GetState() error = %v", err)
	}
	if state != StateUninstalled {
		t.Errorf("GetState() = %v, want %v", state, StateUninstalled)
	}
}

func TestStateManager_SetState(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	sm := NewStateManager(pool)

	// Set state
	err := sm.SetState(ctx, "test_module", StateInstalled, "1.0.0")
	if err != nil {
		t.Fatalf("SetState() error = %v", err)
	}

	// Verify state was set
	state, err := sm.GetState(ctx, "test_module")
	if err != nil {
		t.Fatalf("GetState() error = %v", err)
	}
	if state != StateInstalled {
		t.Errorf("GetState() = %v, want %v", state, StateInstalled)
	}
}

func TestStateManager_ListInstalledModules(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	sm := NewStateManager(pool)

	// First ensure table exists and is empty of test data
	// Set some modules as installed
	err := sm.SetState(ctx, "module_a", StateInstalled, "1.0.0")
	if err != nil {
		t.Fatalf("SetState() error = %v", err)
	}
	err = sm.SetState(ctx, "module_b", StateInstalled, "2.0.0")
	if err != nil {
		t.Fatalf("SetState() error = %v", err)
	}
	err = sm.SetState(ctx, "module_c", StateUninstalled, "1.0.0")
	if err != nil {
		t.Fatalf("SetState() error = %v", err)
	}

	// List installed modules
	modules, err := sm.ListInstalledModules(ctx)
	if err != nil {
		t.Fatalf("ListInstalledModules() error = %v", err)
	}

	// Should have at least module_a and module_b
	found := map[string]bool{}
	for _, m := range modules {
		found[m] = true
	}
	if !found["module_a"] {
		t.Error("module_a should be in installed list")
	}
	if !found["module_b"] {
		t.Error("module_b should be in installed list")
	}
	if found["module_c"] {
		t.Error("module_c should NOT be in installed list (it's uninstalled)")
	}
}

func TestStateManager_GetInstalledVersion(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	sm := NewStateManager(pool)

	// Set state with version
	err := sm.SetState(ctx, "versioned_module", StateInstalled, "3.2.1")
	if err != nil {
		t.Fatalf("SetState() error = %v", err)
	}

	// Get installed version
	version, err := sm.GetInstalledVersion(ctx, "versioned_module")
	if err != nil {
		t.Fatalf("GetInstalledVersion() error = %v", err)
	}
	if version != "3.2.1" {
		t.Errorf("GetInstalledVersion() = %v, want 3.2.1", version)
	}

	// Get version for non-existent module
	version, err = sm.GetInstalledVersion(ctx, "nonexistent")
	if err != nil {
		t.Fatalf("GetInstalledVersion() error = %v", err)
	}
	if version != "" {
		t.Errorf("GetInstalledVersion() for non-existent = %v, want empty", version)
	}
}

func TestStateManager_UpdateLatestVersion(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	sm := NewStateManager(pool)

	// First set state
	err := sm.SetState(ctx, "upgrade_module", StateInstalled, "1.0.0")
	if err != nil {
		t.Fatalf("SetState() error = %v", err)
	}

	// Update latest version
	err = sm.UpdateLatestVersion(ctx, "upgrade_module", "2.0.0")
	if err != nil {
		t.Fatalf("UpdateLatestVersion() error = %v", err)
	}

	// Verify the update (installed version should still be 1.0.0)
	version, err := sm.GetInstalledVersion(ctx, "upgrade_module")
	if err != nil {
		t.Fatalf("GetInstalledVersion() error = %v", err)
	}
	if version != "1.0.0" {
		t.Errorf("GetInstalledVersion() = %v, want 1.0.0 (should not change)", version)
	}
}

func TestStateManager_ListModulesNeedingUpgrade(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	sm := NewStateManager(pool)

	// Set a module that needs upgrade
	err := sm.SetState(ctx, "needs_upgrade", StateInstalled, "1.0.0")
	if err != nil {
		t.Fatalf("SetState() error = %v", err)
	}

	// Update its latest version to be different
	err = sm.UpdateLatestVersion(ctx, "needs_upgrade", "2.0.0")
	if err != nil {
		t.Fatalf("UpdateLatestVersion() error = %v", err)
	}

	// Set a module that doesn't need upgrade
	err = sm.SetState(ctx, "no_upgrade", StateInstalled, "3.0.0")
	if err != nil {
		t.Fatalf("SetState() error = %v", err)
	}

	// List modules needing upgrade
	upgrades, err := sm.ListModulesNeedingUpgrade(ctx)
	if err != nil {
		t.Fatalf("ListModulesNeedingUpgrade() error = %v", err)
	}

	// Should contain needs_upgrade
	found := false
	for _, info := range upgrades {
		if info.Name == "needs_upgrade" {
			found = true
			if info.InstalledVersion != "1.0.0" {
				t.Errorf("InstalledVersion = %v, want 1.0.0", info.InstalledVersion)
			}
			if info.LatestVersion != "2.0.0" {
				t.Errorf("LatestVersion = %v, want 2.0.0", info.LatestVersion)
			}
		}
	}
	if !found {
		t.Error("needs_upgrade should be in upgrade list")
	}
}

func TestStateManager_MarkForUpgrade(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	sm := NewStateManager(pool)

	// Set a module as installed
	err := sm.SetState(ctx, "mark_upgrade", StateInstalled, "1.0.0")
	if err != nil {
		t.Fatalf("SetState() error = %v", err)
	}

	// Mark it for upgrade
	err = sm.MarkForUpgrade(ctx, "mark_upgrade")
	if err != nil {
		t.Fatalf("MarkForUpgrade() error = %v", err)
	}

	// Verify state changed
	state, err := sm.GetState(ctx, "mark_upgrade")
	if err != nil {
		t.Fatalf("GetState() error = %v", err)
	}
	if state != StateToUpgrade {
		t.Errorf("GetState() = %v, want %v", state, StateToUpgrade)
	}
}

func TestStateManager_RegisterModule(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	sm := NewStateManager(pool)

	// Create a test module
	module := &Module{
		Name: "registered_module",
		Manifest: &Manifest{
			Name:        "Registered Module",
			Version:     "1.0.0",
			Description: "A test module",
			Author:      "Test Author",
			Website:     "https://example.com",
		},
	}

	// Register the module
	err := sm.RegisterModule(ctx, module)
	if err != nil {
		t.Fatalf("RegisterModule() error = %v", err)
	}

	// Verify it was registered
	state, err := sm.GetState(ctx, "registered_module")
	if err != nil {
		t.Fatalf("GetState() error = %v", err)
	}
	if state != StateUninstalled {
		t.Errorf("GetState() = %v, want %v (should be uninstalled by default)", state, StateUninstalled)
	}

	// Register again should not error (ON CONFLICT DO NOTHING)
	err = sm.RegisterModule(ctx, module)
	if err != nil {
		t.Fatalf("RegisterModule() second call error = %v", err)
	}
}
