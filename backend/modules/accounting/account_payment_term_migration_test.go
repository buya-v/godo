package accounting

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestAccountPaymentTermMigration applies migration 000016, which creates the
// account.payment.term / account.payment.term.line model surface and the
// reference's foreign keys (the term's company and the line's term). It runs in
// a throwaway schema inside a transaction that rolls back, so the shared test
// database and its module data are untouched.
func TestAccountPaymentTermMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctterm_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	payMigExec(t, txPool, `
		CREATE TABLE res_users (id bigint PRIMARY KEY);
		CREATE TABLE res_company (id serial PRIMARY KEY);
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

	if hasTable("account_payment_term") || hasTable("account_payment_term_line") {
		t.Fatal("payment term tables exist before the migration")
	}

	up, err := os.ReadFile("migrations/000016_account_payment_term.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	for _, name := range []string{"account_payment_term", "account_payment_term_line"} {
		if !hasTable(name) {
			t.Fatalf("%s missing after the up migration", name)
		}
	}

	// Re-applying the migration must be safe (CREATE TABLE IF NOT EXISTS).
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}

	assertBankStatementFK(t, txPool, schema, "account_payment_term", "company_id", "res_company")
	assertBankStatementFK(t, txPool, schema, "account_payment_term_line", "payment_id", "account_payment_term")

	// A term with two lines round-trips, and deleting the term takes its lines
	// with it (ON DELETE CASCADE), matching the reference's schedule shape.
	var termID int
	if err := tx.QueryRow(ctx,
		`INSERT INTO account_payment_term (name, note) VALUES ('ZQ7MigTerm', '<p>ZQ7 note</p>') RETURNING id`).
		Scan(&termID); err != nil {
		t.Fatalf("insert term: %v", err)
	}
	for _, line := range []struct {
		amount float64
		days   int
	}{{30, 0}, {70, 60}} {
		if _, err := tx.Exec(ctx,
			`INSERT INTO account_payment_term_line (payment_id, value, value_amount, delay_type, nb_days, days_next_month)
			 VALUES ($1, 'percent', $2, 'days_after', $3, '10')`, termID, line.amount, line.days); err != nil {
			t.Fatalf("insert term line: %v", err)
		}
	}

	var gotName string
	if err := tx.QueryRow(ctx, `SELECT name FROM account_payment_term WHERE id = $1`, termID).Scan(&gotName); err != nil {
		t.Fatalf("read term: %v", err)
	}
	if gotName != "ZQ7MigTerm" {
		t.Errorf("term name = %q, want ZQ7MigTerm", gotName)
	}
	var lineTotal float64
	if err := tx.QueryRow(ctx,
		`SELECT coalesce(sum(value_amount), 0)::float8 FROM account_payment_term_line WHERE payment_id = $1`, termID).Scan(&lineTotal); err != nil {
		t.Fatalf("sum term lines: %v", err)
	}
	if lineTotal != 100 {
		t.Errorf("term line value_amount sum = %v, want 100", lineTotal)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM account_payment_term WHERE id = $1`, termID); err != nil {
		t.Fatalf("delete term: %v", err)
	}
	var lineCount int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM account_payment_term_line WHERE payment_id = $1`, termID).Scan(&lineCount); err != nil {
		t.Fatalf("recount term lines: %v", err)
	}
	if lineCount != 0 {
		t.Errorf("term lines after deleting the term = %d, want 0 (ON DELETE CASCADE)", lineCount)
	}

	down, err := os.ReadFile("migrations/000016_account_payment_term.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	for _, name := range []string{"account_payment_term", "account_payment_term_line"} {
		if hasTable(name) {
			t.Errorf("%s still present after the down migration", name)
		}
	}
}
