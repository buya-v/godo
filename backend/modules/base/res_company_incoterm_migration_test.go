package base

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestResCompanyIncotermMigration applies base migration 000007, which adds
// res_company.incoterm_id. It runs in a throwaway schema inside a transaction
// that rolls back, so the shared test database is untouched. The foreign key is
// added only when account_incoterms already exists (base does not depend on
// accounting), so the test applies the migration twice: once without the table
// and once with it, to pin both branches.
func TestResCompanyIncotermMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	schema := fmt.Sprintf("rescompanyincoterm_%d", time.Now().UnixNano())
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
			 WHERE table_schema = $1 AND table_name = 'res_company' AND column_name = 'incoterm_id')`,
			schema).Scan(&exists); err != nil {
			t.Fatalf("check incoterm column: %v", err)
		}
		return exists
	}
	hasFK := func() bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_constraint c
			 JOIN pg_class t ON t.oid = c.conrelid
			 JOIN pg_namespace n ON n.oid = t.relnamespace
			 WHERE c.conname = 'res_company_incoterm_id_fkey' AND n.nspname = $1)`,
			schema).Scan(&exists); err != nil {
			t.Fatalf("check incoterm fk: %v", err)
		}
		return exists
	}
	hasIndex := func() bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_indexes
			 WHERE schemaname = $1 AND tablename = 'res_company' AND indexname = 'idx_res_company_incoterm')`,
			schema).Scan(&exists); err != nil {
			t.Fatalf("check incoterm index: %v", err)
		}
		return exists
	}

	up, err := os.ReadFile("migrations/000007_res_company_incoterm.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := os.ReadFile("migrations/000007_res_company_incoterm.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}

	if hasColumn() {
		t.Fatal("res_company already carries incoterm_id before the migration")
	}

	// Branch 1: base alone. The column and index are added; no foreign key
	// because account_incoterms does not exist yet.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration without account_incoterms: %v", err)
	}
	if !hasColumn() {
		t.Fatal("res_company.incoterm_id missing after the up migration")
	}
	if hasFK() {
		t.Error("res_company.incoterm_id foreign key exists although account_incoterms does not")
	}
	if !hasIndex() {
		t.Error("res_company incoterm index missing after the up migration")
	}

	// Branch 2: accounting already installed. Adding account_incoterms and
	// re-applying the (idempotent) migration adds the foreign key.
	exec(`CREATE TABLE account_incoterms (id serial PRIMARY KEY, code varchar(255))`)
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration with account_incoterms: %v", err)
	}
	if !hasFK() {
		t.Fatal("res_company.incoterm_id foreign key missing after account_incoterms exists")
	}
	// Re-applying again must not duplicate the constraint or index.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a third time: %v", err)
	}
	var fkCount int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM pg_constraint c
		 JOIN pg_class t ON t.oid = c.conrelid
		 JOIN pg_namespace n ON n.oid = t.relnamespace
		 WHERE c.conname = 'res_company_incoterm_id_fkey' AND n.nspname = $1`, schema).Scan(&fkCount); err != nil {
		t.Fatalf("recount incoterm fk: %v", err)
	}
	if fkCount != 1 {
		t.Errorf("res_company incoterm fks after re-applying = %d, want 1", fkCount)
	}

	// The foreign key resolves a real incoterm and clears it when the incoterm
	// is deleted (the reference's ON DELETE behaviour).
	var incotermID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO account_incoterms (code) VALUES ('FOB') RETURNING id`).Scan(&incotermID); err != nil {
		t.Fatalf("insert incoterm: %v", err)
	}
	var companyID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO res_company (incoterm_id) VALUES ($1) RETURNING id`, incotermID).Scan(&companyID); err != nil {
		t.Fatalf("insert company with incoterm: %v", err)
	}
	var got int64
	if err := tx.QueryRow(ctx, `SELECT incoterm_id FROM res_company WHERE id = $1`, companyID).Scan(&got); err != nil {
		t.Fatalf("read company incoterm: %v", err)
	}
	if got != incotermID {
		t.Errorf("res_company.incoterm_id = %d, want %d", got, incotermID)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM account_incoterms WHERE id = $1`, incotermID); err != nil {
		t.Fatalf("delete incoterm: %v", err)
	}
	var cleared *int64
	if err := tx.QueryRow(ctx, `SELECT incoterm_id FROM res_company WHERE id = $1`, companyID).Scan(&cleared); err != nil {
		t.Fatalf("read company incoterm after delete: %v", err)
	}
	if cleared != nil {
		t.Errorf("res_company.incoterm_id after the incoterm is deleted = %v, want NULL", *cleared)
	}
	// The failed insert would abort the transaction, so guard it with a
	// savepoint and always roll back to it.
	exec(`SAVEPOINT fk_check`)
	if _, err := tx.Exec(ctx, `INSERT INTO res_company (incoterm_id) VALUES (999999999)`); err == nil {
		t.Error("res_company accepted a dangling incoterm_id; the foreign key is not enforced")
	}
	exec(`ROLLBACK TO SAVEPOINT fk_check`)

	// The down migration removes the column, index and constraint.
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if hasColumn() {
		t.Error("res_company.incoterm_id still present after the down migration")
	}
	if hasFK() {
		t.Error("res_company.incoterm_id foreign key still present after the down migration")
	}
	if hasIndex() {
		t.Error("res_company incoterm index still present after the down migration")
	}
}
