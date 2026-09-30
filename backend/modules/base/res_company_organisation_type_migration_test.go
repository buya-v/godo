package base

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestResCompanyOrganisationTypeMigration applies base migration 000017, which
// adds res_company.organisation_type and backfills it. It runs in a throwaway
// schema inside a transaction that rolls back, so the shared test database is
// untouched. It pins the three properties the migration promises: the column
// is added if absent, every pre-existing row is backfilled to 'company', and
// the up direction is idempotent and does not overwrite a value already set --
// so an upgraded database reaches the same state a fresh install does.
func TestResCompanyOrganisationTypeMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	schema := fmt.Sprintf("rescompanyorgtype_%d", time.Now().UnixNano())
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatalf("exec %q: %v", sql, err)
		}
	}
	exec(`CREATE SCHEMA ` + schema)
	exec(`SET LOCAL search_path TO ` + schema)
	exec(`CREATE TABLE res_company (id serial PRIMARY KEY)`)

	hasColumn := func() bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.columns
			 WHERE table_schema = $1 AND table_name = 'res_company' AND column_name = 'organisation_type')`,
			schema).Scan(&exists); err != nil {
			t.Fatalf("check organisation_type column: %v", err)
		}
		return exists
	}
	countWith := func(value string) int {
		t.Helper()
		var n int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM res_company WHERE organisation_type = $1`, value).Scan(&n); err != nil {
			t.Fatalf("count rows with organisation_type %q: %v", value, err)
		}
		return n
	}

	up, err := os.ReadFile("migrations/000017_res_company_organisation_type.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := os.ReadFile("migrations/000017_res_company_organisation_type.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}

	if hasColumn() {
		t.Fatal("res_company already carries organisation_type before the migration")
	}

	// Three rows predate the classification; none carries a value.
	for i := 0; i < 3; i++ {
		exec(`INSERT INTO res_company DEFAULT VALUES`)
	}

	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	if !hasColumn() {
		t.Fatal("res_company.organisation_type missing after the up migration")
	}
	if got := countWith("company"); got != 3 {
		t.Errorf("rows backfilled to 'company' = %d, want 3", got)
	}

	// Idempotence: re-applying must not fail and must not overwrite a value a
	// later write set. The backfill is scoped to NULL for exactly this reason.
	exec(`UPDATE res_company SET organisation_type = 'government' WHERE id = 1`)
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("re-apply up migration: %v", err)
	}
	if got := countWith("government"); got != 1 {
		t.Errorf("rows keeping 'government' after re-applying = %d, want 1", got)
	}
	if got := countWith("company"); got != 2 {
		t.Errorf("rows still 'company' after re-applying = %d, want 2", got)
	}

	// The down migration removes the column.
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if hasColumn() {
		t.Error("res_company.organisation_type still present after the down migration")
	}

	// Fresh-install equivalence: on a table with no rows the same up migration
	// leaves the column present and backfills nothing, so a fresh install and
	// an upgraded database end at the same schema.
	exec(`DELETE FROM res_company`)
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration on an empty table: %v", err)
	}
	if !hasColumn() {
		t.Error("res_company.organisation_type missing on a fresh install")
	}
	var rows int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM res_company`).Scan(&rows); err != nil {
		t.Fatalf("count rows after fresh-install up: %v", err)
	}
	if rows != 0 {
		t.Errorf("rows after fresh-install up = %d, want 0", rows)
	}
}
