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
