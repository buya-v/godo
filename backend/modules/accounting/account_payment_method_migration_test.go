package accounting

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestAccountPaymentMethodMigration applies migration 000016, which creates the
// account.payment.method table and seeds the reference's two manual methods
// under the reference's own xmlids. The parent tables are created in a
// throwaway schema inside a transaction that rolls back, so the shared test
// database and its module data are untouched.
func TestAccountPaymentMethodMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctpaymethod_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	// Minimal stand-ins for the tables the migration references: res_users for
	// the authorship columns and ir_model_data for the two xmlid rows.
	payMigExec(t, txPool, `
		CREATE TABLE res_users (id bigint PRIMARY KEY);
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

	if hasTable("account_payment_method") {
		t.Fatal("account_payment_method exists before the migration")
	}

	up, err := os.ReadFile("migrations/000017_account_payment_method.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	if !hasTable("account_payment_method") {
		t.Fatal("account_payment_method missing after the up migration")
	}

	// The two seeded methods carry the reference's measured values: name
	// "Manual Payment", code "manual", one row per direction.
	type method struct {
		id          int
		name        string
		code        string
		paymentType string
	}
	rows, err := tx.Query(ctx,
		`SELECT id, name, code, payment_type FROM account_payment_method
		 WHERE code = 'manual' ORDER BY payment_type`)
	if err != nil {
		t.Fatalf("read seeded methods: %v", err)
	}
	var seeded []method
	for rows.Next() {
		var m method
		if err := rows.Scan(&m.id, &m.name, &m.code, &m.paymentType); err != nil {
			t.Fatalf("scan seeded method: %v", err)
		}
		seeded = append(seeded, m)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate seeded methods: %v", err)
	}
	if len(seeded) != 2 {
		t.Fatalf("seeded manual methods = %d, want 2: %+v", len(seeded), seeded)
	}
	if seeded[0].paymentType != "inbound" || seeded[1].paymentType != "outbound" {
		t.Errorf("seeded payment types = (%q, %q), want (inbound, outbound)",
			seeded[0].paymentType, seeded[1].paymentType)
	}
	for _, m := range seeded {
		if m.name != "Manual Payment" || m.code != "manual" {
			t.Errorf("seeded method id=%d = (%q, %q), want (Manual Payment, manual)", m.id, m.name, m.code)
		}
	}

	// Each seeded row is resolvable from the reference's own xmlid.
	for xmlid, wantType := range map[string]string{
		"account_payment_method_manual_in":  "inbound",
		"account_payment_method_manual_out": "outbound",
	} {
		var (
			resModel string
			resID    int
			gotType  string
		)
		if err := tx.QueryRow(ctx,
			`SELECT d.model, d.res_id, m.payment_type
			 FROM ir_model_data d JOIN account_payment_method m ON m.id = d.res_id
			 WHERE d.module = 'account' AND d.name = $1`, xmlid).Scan(&resModel, &resID, &gotType); err != nil {
			t.Fatalf("resolve xmlid account.%s: %v", xmlid, err)
		}
		if resModel != "account.payment.method" {
			t.Errorf("xmlid account.%s points at model %q, want account.payment.method", xmlid, resModel)
		}
		if gotType != wantType {
			t.Errorf("xmlid account.%s resolves to payment_type %q, want %q", xmlid, gotType, wantType)
		}
	}

	// Re-applying the migration must be safe and must not duplicate rows.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}
	var methodCount, xmlidCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM account_payment_method`).Scan(&methodCount); err != nil {
		t.Fatalf("recount methods: %v", err)
	}
	if methodCount != 2 {
		t.Errorf("manual methods after re-applying = %d, want 2", methodCount)
	}
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM ir_model_data WHERE module = 'account'
		   AND name IN ('account_payment_method_manual_in', 'account_payment_method_manual_out')`).
		Scan(&xmlidCount); err != nil {
		t.Fatalf("recount xmlids: %v", err)
	}
	if xmlidCount != 2 {
		t.Errorf("xmlid rows after re-applying = %d, want 2", xmlidCount)
	}

	down, err := os.ReadFile("migrations/000017_account_payment_method.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if hasTable("account_payment_method") {
		t.Error("account_payment_method still present after the down migration")
	}
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM ir_model_data WHERE module = 'account'
		   AND name IN ('account_payment_method_manual_in', 'account_payment_method_manual_out')`).
		Scan(&xmlidCount); err != nil {
		t.Fatalf("recount xmlids after down: %v", err)
	}
	if xmlidCount != 0 {
		t.Errorf("xmlid rows after the down migration = %d, want 0", xmlidCount)
	}
}
