package accounting

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
)

// TestAccountBankStatementMigration applies migration 000015, which creates the
// account.bank.statement / account.bank.statement.line model surface and the
// foreign keys between them and the models they name. The parent tables are
// created in a throwaway schema inside a transaction that rolls back, so the
// shared test database and its module data are untouched.
func TestAccountBankStatementMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctstmt_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	payMigExec(t, txPool, `
		CREATE TABLE res_users (id bigint PRIMARY KEY);
		CREATE TABLE res_partner (id serial PRIMARY KEY);
		CREATE TABLE account_journal (id serial PRIMARY KEY);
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

	if hasTable("account_bank_statement") || hasTable("account_bank_statement_line") {
		t.Fatal("bank statement tables exist before the migration")
	}

	up, err := os.ReadFile("migrations/000015_account_bank_statement.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	for _, name := range []string{"account_bank_statement", "account_bank_statement_line"} {
		if !hasTable(name) {
			t.Fatalf("%s missing after the up migration", name)
		}
	}

	// Re-applying the migration must be safe (CREATE TABLE IF NOT EXISTS).
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}

	// The tables carry the reference's foreign keys for the columns this slice
	// models: the statement's journal, and the line's statement and partner.
	assertBankStatementFK(t, txPool, schema, "account_bank_statement", "journal_id", "account_journal")
	assertBankStatementFK(t, txPool, schema, "account_bank_statement_line", "statement_id", "account_bank_statement")
	assertBankStatementFK(t, txPool, schema, "account_bank_statement_line", "partner_id", "res_partner")

	// A statement with one line round-trips, and deleting the statement takes
	// the line with it (ON DELETE CASCADE).
	var journalID, statementID, partnerID int
	if err := tx.QueryRow(ctx, `INSERT INTO account_journal DEFAULT VALUES RETURNING id`).Scan(&journalID); err != nil {
		t.Fatalf("insert journal: %v", err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO res_partner DEFAULT VALUES RETURNING id`).Scan(&partnerID); err != nil {
		t.Fatalf("insert partner: %v", err)
	}
	if err := tx.QueryRow(ctx,
		`INSERT INTO account_bank_statement (name, date, balance_start, balance_end_real, journal_id)
		 VALUES ('ZQ7MigStatement', '2026-01-31', 100.00, 140.00, $1) RETURNING id`, journalID).Scan(&statementID); err != nil {
		t.Fatalf("insert statement: %v", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO account_bank_statement_line (statement_id, amount, partner_id, payment_ref)
		 VALUES ($1, 40.00, $2, 'ZQ7MigLine')`, statementID, partnerID); err != nil {
		t.Fatalf("insert statement line: %v", err)
	}

	var gotName string
	var gotStart, gotEnd float64
	if err := tx.QueryRow(ctx,
		`SELECT name, balance_start::float8, balance_end_real::float8 FROM account_bank_statement WHERE id = $1`, statementID).
		Scan(&gotName, &gotStart, &gotEnd); err != nil {
		t.Fatalf("read statement: %v", err)
	}
	if gotName != "ZQ7MigStatement" || gotStart != 100 || gotEnd != 140 {
		t.Errorf("statement = (%q, %v, %v), want (ZQ7MigStatement, 100, 140)", gotName, gotStart, gotEnd)
	}
	var gotRef string
	var gotAmount float64
	if err := tx.QueryRow(ctx,
		`SELECT payment_ref, amount::float8 FROM account_bank_statement_line WHERE statement_id = $1`, statementID).
		Scan(&gotRef, &gotAmount); err != nil {
		t.Fatalf("read statement line: %v", err)
	}
	if gotRef != "ZQ7MigLine" || gotAmount != 40 {
		t.Errorf("statement line = (%q, %v), want (ZQ7MigLine, 40)", gotRef, gotAmount)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM account_bank_statement WHERE id = $1`, statementID); err != nil {
		t.Fatalf("delete statement: %v", err)
	}
	var lineCount int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM account_bank_statement_line WHERE statement_id = $1`, statementID).Scan(&lineCount); err != nil {
		t.Fatalf("recount statement lines: %v", err)
	}
	if lineCount != 0 {
		t.Errorf("statement lines after deleting the statement = %d, want 0 (ON DELETE CASCADE)", lineCount)
	}

	down, err := os.ReadFile("migrations/000015_account_bank_statement.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	for _, name := range []string{"account_bank_statement", "account_bank_statement_line"} {
		if hasTable(name) {
			t.Errorf("%s still present after the down migration", name)
		}
	}
}

// assertBankStatementFK fails when table does not carry a foreign key from
// column to refTable.
func assertBankStatementFK(t *testing.T, pool *db.Pool, schema, table, column, refTable string) {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(context.Background(),
		`SELECT EXISTS (
			SELECT 1
			FROM pg_constraint c
			JOIN pg_class t ON t.oid = c.conrelid
			JOIN pg_namespace n ON n.oid = t.relnamespace
			JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY (c.conkey)
			WHERE n.nspname = $1 AND t.relname = $2 AND a.attname = $3
			  AND c.contype = 'f' AND c.confrelid = to_regclass($4)
		)`, schema, table, column, refTable).Scan(&exists); err != nil {
		t.Fatalf("check %s.%s foreign key: %v", table, column, err)
	}
	if !exists {
		t.Errorf("%s.%s has no foreign key to %s", table, column, refTable)
	}
}
