package modules_test

import (
	"context"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"

	// Register real module models so the installer can bootstrap them into
	// ir_model during Install.
	_ "github.com/buya-v/godo/modules/base"
	_ "github.com/buya-v/godo/modules/project"
)

// TestProjectInstall_CreatesTaskColumns guards the project.task / project.project
// schema against the pinned Odoo 18 reference. APP-PROJ-001e: project.task's end
// field is a DATETIME ('Ending Date'), the reference has no project.task
// date_start or progress at all, and project.project's end field is `date`
// ('Expiration Date'), not date_end.
func TestProjectInstall_CreatesTaskColumns(t *testing.T) {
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

	// Best-effort cleanup so the schema path is deterministic, and restore the
	// module to an uninstalled state afterwards.
	_ = installer.Uninstall(ctx, "project")
	t.Cleanup(func() {
		_ = installer.Uninstall(ctx, "project")
	})

	if err := installer.Install(ctx, "project"); err != nil {
		t.Fatalf("install project: %v", err)
	}
	assertInstalled(t, sm, "project")

	// The reference's project.task.date_end is a datetime.
	var endType string
	if err := pool.QueryRow(ctx, `
		SELECT data_type FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name = 'project_task'
		  AND column_name = 'date_end'
	`).Scan(&endType); err != nil {
		t.Fatalf("read project_task.date_end data type: %v", err)
	}
	if endType != "timestamp without time zone" {
		t.Errorf("project_task.date_end data type = %q, want timestamp without time zone (reference project.task.date_end is a datetime)", endType)
	}

	// migration 000011 drops the two godo-only columns.
	for _, col := range []string{"date_start", "progress"} {
		var exists bool
		if err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'public'
				  AND table_name = 'project_task'
				  AND column_name = $1
			)
		`, col).Scan(&exists); err != nil {
			t.Fatalf("check column %s: %v", col, err)
		}
		if exists {
			t.Errorf("project_task column %q must not exist: the pinned reference declares no such field", col)
		}
	}

	// project.project's end field is `date`, and date_end must be gone.
	var projectDateType string
	if err := pool.QueryRow(ctx, `
		SELECT data_type FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name = 'project_project'
		  AND column_name = 'date'
	`).Scan(&projectDateType); err != nil {
		t.Fatalf("read project_project.date data type: %v", err)
	}
	if projectDateType != "date" {
		t.Errorf("project_project.date data type = %q, want date (reference project.project.date is a DATE)", projectDateType)
	}
	var projectDateEndExists bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'public'
			  AND table_name = 'project_project'
			  AND column_name = 'date_end'
		)
	`).Scan(&projectDateEndExists); err != nil {
		t.Fatalf("check project_project.date_end: %v", err)
	}
	if projectDateEndExists {
		t.Error("project_project.date_end must not exist: the pinned reference's end field is `date`")
	}

	// Same-named reference fields whose shape must match: Odoo 18 declares
	// project.task.date_deadline as a datetime and creates tasks with
	// state = '01_in_progress' when none is supplied.
	var deadlineType string
	if err := pool.QueryRow(ctx, `
		SELECT data_type FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name = 'project_task'
		  AND column_name = 'date_deadline'
	`).Scan(&deadlineType); err != nil {
		t.Fatalf("read project_task.date_deadline data type: %v", err)
	}
	if deadlineType != "timestamp without time zone" {
		t.Errorf("project_task.date_deadline data type = %q, want timestamp without time zone (reference project.task.date_deadline is a datetime)", deadlineType)
	}

	var stateDefault string
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(column_default, '')
		FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name = 'project_task'
		  AND column_name = 'state'
	`).Scan(&stateDefault); err != nil {
		t.Fatalf("read project_task.state default: %v", err)
	}
	if !strings.Contains(stateDefault, "01_in_progress") {
		t.Errorf("project_task.state default = %q, want it to be the reference's '01_in_progress'", stateDefault)
	}
}

// TestProjectInstall_UserAclMatchesReference guards the project user group's
// model access against the pinned reference: an internal project user may read
// project.project but not write or create it, and may read/write/create (but
// not delete) project.task. godo shipped perm_write=1 on project.project,
// which let a project user rename a project it could see.
func TestProjectInstall_UserAclMatchesReference(t *testing.T) {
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

	// Best-effort cleanup so the ACL rows are deterministic, and restore the
	// module to an uninstalled state afterwards.
	_ = installer.Uninstall(ctx, "project")
	t.Cleanup(func() {
		_ = installer.Uninstall(ctx, "project")
	})

	if err := installer.Install(ctx, "project"); err != nil {
		t.Fatalf("install project: %v", err)
	}
	assertInstalled(t, sm, "project")

	want := []struct {
		name                        string
		read, write, create, unlink bool
	}{
		{"project.project user", true, false, false, false},
		{"project.task user", true, true, true, false},
	}
	for _, exp := range want {
		var read, write, create, unlink bool
		if err := pool.QueryRow(ctx, `
			SELECT perm_read, perm_write, perm_create, perm_unlink
			FROM ir_model_access
			WHERE name = $1
		`, exp.name).Scan(&read, &write, &create, &unlink); err != nil {
			t.Errorf("read ir.model.access %q: %v", exp.name, err)
			continue
		}
		if read != exp.read || write != exp.write || create != exp.create || unlink != exp.unlink {
			t.Errorf("%s = read:%v write:%v create:%v unlink:%v, want read:%v write:%v create:%v unlink:%v",
				exp.name, read, write, create, unlink, exp.read, exp.write, exp.create, exp.unlink)
		}
	}
}
