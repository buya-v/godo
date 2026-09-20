package modules_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestInstaller_UpgradeAppliesUnrecordedMigrationWithoutVersionBump is the
// executable slice for the MOD-003 "migration added without a version bump"
// trap. A module can gain a migration file while its __manifest__.json version
// stays the same. Upgrade used to return early whenever the installed version
// equalled the manifest version, so that migration was skipped forever and the
// CLI reported a successful upgrade. Upgrade must instead apply the unrecorded
// migration, and only report "already up to date" when there is genuinely
// nothing left to apply.
func TestInstaller_UpgradeAppliesUnrecordedMigrationWithoutVersionBump(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	clearRollbackHooks(t)
	wipeRollbackModule(t, ctx, pool)
	t.Cleanup(func() { clearRollbackHooks(t); wipeRollbackModule(t, ctx, pool) })

	// Baseline release 1.0.0 ships migration 000001 (creates xtroll_probe).
	parentDir := writeRollbackModule(t, "1.0.0", "Mutable v1", "Pinned v1")
	installer, _ := newRollbackStack(t, parentDir, pool, reg)
	sm := modules.NewStateManager(pool)

	if err := installer.Install(ctx, rollbackModuleName); err != nil {
		t.Fatalf("baseline install: %v", err)
	}
	if got := rollbackMigrationCount(ctx, pool); got != 1 {
		t.Fatalf("baseline migration records = %d, want 1", got)
	}

	// Add migration 000002 on disk WITHOUT touching the manifest version; the
	// discoverer's cached manifest therefore still reports 1.0.0.
	moduleDir := filepath.Join(parentDir, rollbackModuleName)
	writeRollbackMigration0002(t, moduleDir)

	if err := installer.Upgrade(ctx, rollbackModuleName); err != nil {
		t.Fatalf("upgrade with an unrecorded migration (unchanged version): %v", err)
	}

	// The unrecorded migration must have been applied and recorded even though
	// the version never moved.
	if got := rollbackMigrationCount(ctx, pool); got != 2 {
		t.Fatalf("after migration-only upgrade: migration records = %d, want 2", got)
	}
	if !rollbackColumnExists(ctx, pool, rollbackProbeTable, rollbackProbeColumn) {
		t.Fatalf("after migration-only upgrade: column %s.%s is missing", rollbackProbeTable, rollbackProbeColumn)
	}
	if got := installedVersionT(t, sm, pool, rollbackModuleName); got != "1.0.0" {
		t.Fatalf("after migration-only upgrade: installed_version = %q, want still %q", got, "1.0.0")
	}

	// A second upgrade with nothing new is a no-op and must say so rather than
	// reporting another successful upgrade.
	err := installer.Upgrade(ctx, rollbackModuleName)
	if !errors.Is(err, modules.ErrAlreadyUpToDate) {
		t.Fatalf("second upgrade error = %v, want ErrAlreadyUpToDate", err)
	}
}

// TestInstaller_CheckForUpgradesDiscoversUnrecordedMigrationWithoutVersionBump
// is the MOD-003c slice: the discovery path must agree with the execution
// path. Once a module has gained an unrecorded migration while its manifest
// version stayed the same, CheckForUpgrades -- and therefore UpgradeAll,
// which consumes it, i.e. the no-argument `godo module upgrade` path -- must
// report the module instead of silently doing nothing.
func TestInstaller_CheckForUpgradesDiscoversUnrecordedMigrationWithoutVersionBump(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	clearRollbackHooks(t)
	wipeRollbackModule(t, ctx, pool)
	t.Cleanup(func() { clearRollbackHooks(t); wipeRollbackModule(t, ctx, pool) })

	// Baseline release 1.0.0 ships migration 000001 (creates xtroll_probe).
	parentDir := writeRollbackModule(t, "1.0.0", "Mutable v1", "Pinned v1")
	installer, _ := newRollbackStack(t, parentDir, pool, reg)

	if err := installer.Install(ctx, rollbackModuleName); err != nil {
		t.Fatalf("baseline install: %v", err)
	}
	if got := rollbackMigrationCount(ctx, pool); got != 1 {
		t.Fatalf("baseline migration records = %d, want 1", got)
	}

	// A clean install has nothing to report; only xtroll is known to this
	// discoverer, so other installed modules are skipped.
	upgrades, err := installer.CheckForUpgrades(ctx)
	if err != nil {
		t.Fatalf("CheckForUpgrades (clean): %v", err)
	}
	if len(upgrades) != 0 {
		t.Fatalf("CheckForUpgrades (clean) = %+v, want none", upgrades)
	}

	// Add migration 000002 on disk WITHOUT touching the manifest version; the
	// discoverer's cached manifest therefore still reports 1.0.0 and the
	// version-only comparison this test pins would see no change.
	moduleDir := filepath.Join(parentDir, rollbackModuleName)
	writeRollbackMigration0002(t, moduleDir)

	upgrades, err = installer.CheckForUpgrades(ctx)
	if err != nil {
		t.Fatalf("CheckForUpgrades (migration-only): %v", err)
	}
	found := false
	for _, info := range upgrades {
		if info.Name == rollbackModuleName {
			found = true
			if info.InstalledVersion != "1.0.0" || info.LatestVersion != "1.0.0" {
				t.Fatalf("migration-only upgrade info = %+v, want version 1.0.0/1.0.0", info)
			}
		}
	}
	if !found {
		t.Fatalf("CheckForUpgrades (migration-only) = %+v, want %s reported", upgrades, rollbackModuleName)
	}

	// The no-argument path end to end: UpgradeAll consumes CheckForUpgrades
	// and must actually apply the migration-only change.
	upgraded, err := installer.UpgradeAll(ctx)
	if err != nil {
		t.Fatalf("UpgradeAll (migration-only): %v", err)
	}
	if len(upgraded) != 1 || upgraded[0] != rollbackModuleName {
		t.Fatalf("UpgradeAll (migration-only) = %v, want [%s]", upgraded, rollbackModuleName)
	}
	if got := rollbackMigrationCount(ctx, pool); got != 2 {
		t.Fatalf("after UpgradeAll: migration records = %d, want 2", got)
	}
	if !rollbackColumnExists(ctx, pool, rollbackProbeTable, rollbackProbeColumn) {
		t.Fatalf("after UpgradeAll: column %s.%s is missing", rollbackProbeTable, rollbackProbeColumn)
	}
}
