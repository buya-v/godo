package base

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestDropIrModuleModuleOrphanAuditColumnsMigration applies base migration
// 000018, which drops ir_module_module.created_at / updated_at -- the orphaned
// pair core migration 000034 left behind because the table already carried the
// Odoo-named create_date / write_date and the rename would have collided.
//
// It runs in a throwaway schema inside a transaction that rolls back, so the
// shared test database is untouched. It pins that both orphan columns are
// present beforehand, absent afterwards, that create_date / write_date survive
// with their values untouched, that re-applying the up direction is idempotent,
// and that the down direction re-adds both columns.
func TestDropIrModuleModuleOrphanAuditColumnsMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	schema := fmt.Sprintf("droporphanaudit_%d", time.Now().UnixNano())
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatalf("exec %q: %v", sql, err)
		}
	}
	exec(`CREATE SCHEMA ` + schema)
	exec(`SET LOCAL search_path TO ` + schema)
	exec(`CREATE TABLE ir_module_module (
		id serial PRIMARY KEY,
		create_date timestamp,
		write_date timestamp,
		created_at timestamp,
		updated_at timestamp)`)

	hasColumn := func(column string) bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.columns
			 WHERE table_schema = $1 AND table_name = 'ir_module_module' AND column_name = $2)`,
			schema, column).Scan(&exists); err != nil {
			t.Fatalf("check %s column: %v", column, err)
		}
		return exists
	}

	up, err := os.ReadFile("migrations/000018_ir_module_module_drop_orphan_audit_columns.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := os.ReadFile("migrations/000018_ir_module_module_drop_orphan_audit_columns.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}

	if !hasColumn("created_at") {
		t.Fatal("ir_module_module.created_at missing before the migration")
	}
	if !hasColumn("updated_at") {
		t.Fatal("ir_module_module.updated_at missing before the migration")
	}

	// Two rows carry the real per-row history in create_date/write_date while
	// the orphan pair points at one artificial backfill timestamp, matching the
	// shape the migration cleans up on the dev database.
	exec(`INSERT INTO ir_module_module (create_date, write_date, created_at, updated_at) VALUES
		('2026-09-01 01:12:01.47045', '2026-09-08 05:08:08.770515', '2026-09-10 10:55:56.031598', '2026-09-10 10:55:56.031598'),
		('2026-09-15 01:06:20.46672', '2026-09-30 05:01:07.833008', '2026-09-10 10:55:56.031598', '2026-09-10 10:55:56.031598')`)

	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	if hasColumn("created_at") {
		t.Error("ir_module_module.created_at still present after the up migration")
	}
	if hasColumn("updated_at") {
		t.Error("ir_module_module.updated_at still present after the up migration")
	}
	if !hasColumn("create_date") {
		t.Fatal("create_date must survive the up migration")
	}
	if !hasColumn("write_date") {
		t.Fatal("write_date must survive the up migration")
	}

	// The real history is untouched.
	wantHistory := map[int][2]string{
		1: {"2026-09-01 01:12:01.47045", "2026-09-08 05:08:08.770515"},
		2: {"2026-09-15 01:06:20.46672", "2026-09-30 05:01:07.833008"},
	}
	for id, want := range wantHistory {
		var create, write string
		if err := tx.QueryRow(ctx,
			`SELECT create_date::text, write_date::text FROM ir_module_module WHERE id = $1`, id).
			Scan(&create, &write); err != nil {
			t.Fatalf("query row %d: %v", id, err)
		}
		if create != want[0] || write != want[1] {
			t.Errorf("row %d history after up = (%q, %q), want (%q, %q)", id, create, write, want[0], want[1])
		}
	}

	// Idempotence: re-applying the up migration must not fail.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("re-apply up migration: %v", err)
	}
	if hasColumn("created_at") || hasColumn("updated_at") {
		t.Error("orphan audit columns present after re-applying the up migration")
	}

	// The down migration re-adds both columns.
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if !hasColumn("created_at") {
		t.Error("ir_module_module.created_at missing after the down migration")
	}
	if !hasColumn("updated_at") {
		t.Error("ir_module_module.updated_at missing after the down migration")
	}
	// The real history still survives the round trip.
	var create, write string
	if err := tx.QueryRow(ctx,
		`SELECT create_date::text, write_date::text FROM ir_module_module WHERE id = 1`).
		Scan(&create, &write); err != nil {
		t.Fatalf("query row 1 after down: %v", err)
	}
	if create != "2026-09-01 01:12:01.47045" || write != "2026-09-08 05:08:08.770515" {
		t.Errorf("row 1 history after down = (%q, %q), want untouched", create, write)
	}
}
