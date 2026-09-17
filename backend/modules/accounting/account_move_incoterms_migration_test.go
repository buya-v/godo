package accounting

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestAccountMoveIncotermsMigration applies migration 000019, which adds the
// two stored account.move columns that point an invoice at account.incoterms
// (invoice_incoterm_id and incoterm_location). It runs in a throwaway schema
// inside a transaction that rolls back, so the shared test database and its
// module data are untouched; account_incoterms is created in that schema so the
// foreign key resolves the same way it does after 000018 on a real database.
func TestAccountMoveIncotermsMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctmoveincoterm_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	payMigExec(t, txPool, `
		CREATE TABLE account_move (id serial PRIMARY KEY);
		CREATE TABLE account_incoterms (id serial PRIMARY KEY, code varchar(255), name varchar(255));
	`)

	hasColumn := func(name string) bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.columns
			 WHERE table_schema = $1 AND table_name = 'account_move' AND column_name = $2)`,
			schema, name).Scan(&exists); err != nil {
			t.Fatalf("check %s column: %v", name, err)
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
			 WHERE c.conname = 'account_move_invoice_incoterm_id_fkey' AND n.nspname = $1)`,
			schema).Scan(&exists); err != nil {
			t.Fatalf("check incoterm fk: %v", err)
		}
		return exists
	}

	if hasColumn("invoice_incoterm_id") || hasColumn("incoterm_location") {
		t.Fatal("account_move already carries the incoterm columns before the migration")
	}

	up, err := os.ReadFile("migrations/000019_account_move_incoterms.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	if !hasColumn("invoice_incoterm_id") || !hasColumn("incoterm_location") {
		t.Fatal("account_move incoterm columns missing after the up migration")
	}
	if !hasFK() {
		t.Error("account_move.invoice_incoterm_id foreign key missing after the up migration")
	}

	// A set incoterm and location round-trip on the new columns, and the FK
	// rejects a dangling pointer.
	var incotermID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO account_incoterms (code, name) VALUES ('FOB', 'FREE ON BOARD') RETURNING id`).Scan(&incotermID); err != nil {
		t.Fatalf("insert incoterm: %v", err)
	}
	var moveID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO account_move (invoice_incoterm_id, incoterm_location) VALUES ($1, 'Port of Shanghai') RETURNING id`,
		incotermID).Scan(&moveID); err != nil {
		t.Fatalf("insert move with incoterm: %v", err)
	}
	var gotIncoterm int64
	var gotLocation string
	if err := tx.QueryRow(ctx,
		`SELECT invoice_incoterm_id, incoterm_location FROM account_move WHERE id = $1`, moveID).
		Scan(&gotIncoterm, &gotLocation); err != nil {
		t.Fatalf("read move incoterm: %v", err)
	}
	if gotIncoterm != incotermID || gotLocation != "Port of Shanghai" {
		t.Errorf("account_move incoterm read back (%d, %q), want (%d, %q)", gotIncoterm, gotLocation, incotermID, "Port of Shanghai")
	}
	// The failing insert aborts the transaction, so guard it with a savepoint
	// and always roll back to it to keep the rest of the case runnable.
	if _, err := tx.Exec(ctx, `SAVEPOINT fk_check`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO account_move (invoice_incoterm_id) VALUES (999999999)`); err == nil {
		t.Error("account_move accepted a dangling invoice_incoterm_id; the foreign key is not enforced")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT fk_check`); err != nil {
		t.Fatalf("rollback to savepoint: %v", err)
	}

	// Re-applying the migration must be safe: no duplicate FK, columns intact
	// and the existing row unchanged.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}
	var fkCount int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM pg_constraint c
		 JOIN pg_class t ON t.oid = c.conrelid
		 JOIN pg_namespace n ON n.oid = t.relnamespace
		 WHERE c.conname = 'account_move_invoice_incoterm_id_fkey' AND n.nspname = $1`, schema).Scan(&fkCount); err != nil {
		t.Fatalf("recount incoterm fk: %v", err)
	}
	if fkCount != 1 {
		t.Errorf("account_move incoterm fks after re-applying = %d, want 1", fkCount)
	}
	if err := tx.QueryRow(ctx,
		`SELECT invoice_incoterm_id, incoterm_location FROM account_move WHERE id = $1`, moveID).
		Scan(&gotIncoterm, &gotLocation); err != nil {
		t.Fatalf("read move incoterm after re-applying: %v", err)
	}
	if gotIncoterm != incotermID || gotLocation != "Port of Shanghai" {
		t.Errorf("account_move incoterm after re-applying = (%d, %q), want (%d, %q)", gotIncoterm, gotLocation, incotermID, "Port of Shanghai")
	}

	down, err := os.ReadFile("migrations/000019_account_move_incoterms.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if hasColumn("invoice_incoterm_id") || hasColumn("incoterm_location") {
		t.Error("account_move incoterm columns still present after the down migration")
	}
	if hasFK() {
		t.Error("account_move incoterm foreign key still present after the down migration")
	}
}
