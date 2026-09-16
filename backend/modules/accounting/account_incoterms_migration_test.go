package accounting

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestAccountIncotermsMigration applies migration 000018, which creates the
// account.incoterms model surface, seeds the pinned reference's 11 incoterms
// and records them under the reference's own xmlids. It runs in a throwaway
// schema inside a transaction that rolls back, so the shared test database and
// its module data are untouched.
func TestAccountIncotermsMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctincoterm_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	payMigExec(t, txPool, `
		CREATE TABLE res_users (id bigint PRIMARY KEY);
		CREATE TABLE res_company (id serial PRIMARY KEY);
		CREATE TABLE ir_model_data (
			id serial PRIMARY KEY,
			module varchar(255) NOT NULL,
			name varchar(255) NOT NULL,
			model varchar(255) NOT NULL,
			res_id integer NOT NULL,
			UNIQUE (module, name)
		);
	`)

	hasTable := func(name string) bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.tables
			 WHERE table_schema = $1 AND table_name = $2)`, schema, name).Scan(&exists); err != nil {
			t.Fatalf("check %s table: %v", name, err)
		}
		return exists
	}

	if hasTable("account_incoterms") {
		t.Fatal("account_incoterms exists before the migration")
	}

	up, err := os.ReadFile("migrations/000018_account_incoterms.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	if !hasTable("account_incoterms") {
		t.Fatal("account_incoterms missing after the up migration")
	}

	// The reference's 11 incoterms must be seeded with their exact names and
	// codes, all active.
	want := map[string]string{
		"EXW": "EX WORKS",
		"FCA": "FREE CARRIER",
		"FAS": "FREE ALONGSIDE SHIP",
		"FOB": "FREE ON BOARD",
		"CFR": "COST AND FREIGHT",
		"CIF": "COST, INSURANCE AND FREIGHT",
		"CPT": "CARRIAGE PAID TO",
		"CIP": "CARRIAGE AND INSURANCE PAID TO",
		"DPU": "DELIVERED AT PLACE UNLOADED",
		"DAP": "DELIVERED AT PLACE",
		"DDP": "DELIVERED DUTY PAID",
	}

	rows, err := tx.Query(ctx, `SELECT code, name, active FROM account_incoterms`)
	if err != nil {
		t.Fatalf("read seeded incoterms: %v", err)
	}
	got := map[string]string{}
	inactive := 0
	for rows.Next() {
		var code, name string
		var active bool
		if err := rows.Scan(&code, &name, &active); err != nil {
			t.Fatalf("scan incoterm: %v", err)
		}
		got[code] = name
		if !active {
			inactive++
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate incoterms: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("seeded incoterms = %d, want %d", len(got), len(want))
	}
	for code, name := range want {
		if got[code] != name {
			t.Errorf("incoterm %s name = %q, want %q", code, got[code], name)
		}
	}
	if inactive != 0 {
		t.Errorf("%d seeded incoterms are inactive, want 0", inactive)
	}

	// Each row carries the reference's xmlid (account.incoterm_<CODE>), which
	// is how a comparison resolves the godo row by code.
	var xmlidCount int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM ir_model_data
		 WHERE module = 'account' AND model = 'account.incoterms'`).Scan(&xmlidCount); err != nil {
		t.Fatalf("count incoterm xmlids: %v", err)
	}
	if xmlidCount != len(want) {
		t.Errorf("incoterm xmlids = %d, want %d", xmlidCount, len(want))
	}
	var exwResID int
	if err := tx.QueryRow(ctx,
		`SELECT d.res_id FROM ir_model_data d
		 JOIN account_incoterms i ON i.id = d.res_id
		 WHERE d.module = 'account' AND d.name = 'incoterm_EXW' AND i.code = 'EXW'`).Scan(&exwResID); err != nil {
		t.Errorf("account.incoterm_EXW does not resolve to the EXW row: %v", err)
	}

	// Re-applying the migration must be safe and must neither duplicate the
	// rows nor the xmlids.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}
	var rowCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM account_incoterms`).Scan(&rowCount); err != nil {
		t.Fatalf("recount incoterms: %v", err)
	}
	if rowCount != len(want) {
		t.Errorf("incoterms after re-applying the migration = %d, want %d", rowCount, len(want))
	}
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM ir_model_data WHERE model = 'account.incoterms'`).Scan(&xmlidCount); err != nil {
		t.Fatalf("recount incoterm xmlids: %v", err)
	}
	if xmlidCount != len(want) {
		t.Errorf("incoterm xmlids after re-applying = %d, want %d", xmlidCount, len(want))
	}

	down, err := os.ReadFile("migrations/000018_account_incoterms.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if hasTable("account_incoterms") {
		t.Error("account_incoterms still present after the down migration")
	}
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM ir_model_data WHERE model = 'account.incoterms'`).Scan(&xmlidCount); err != nil {
		t.Fatalf("count xmlids after down migration: %v", err)
	}
	if xmlidCount != 0 {
		t.Errorf("incoterm xmlids after the down migration = %d, want 0", xmlidCount)
	}
}
