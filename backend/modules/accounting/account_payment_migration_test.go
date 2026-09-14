package accounting

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
	"github.com/jackc/pgx/v5"
)

// TestAccountPaymentMigration applies migration 000004, which creates
// account_payment and seeds the bank journal, the outstanding receipts /
// payments accounts, the receivable / payable accounts and the payment
// sequence action_post needs. The parent tables the foreign keys and the seed
// lookups need are created in a throwaway schema inside a transaction that
// rolls back, so the shared test database and its module data are untouched.
func TestAccountPaymentMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctpay_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	payMigExec(t, txPool, `
		CREATE TABLE res_company (id bigint PRIMARY KEY);
		CREATE TABLE res_partner (id bigint PRIMARY KEY);
		CREATE TABLE res_users (id bigint PRIMARY KEY);
		CREATE TABLE account_account_type (id bigint PRIMARY KEY, type text);
		CREATE TABLE account_account (
			id serial PRIMARY KEY, code text, name text, user_type_id bigint,
			internal_type text, reconcile boolean, company_id bigint);
		CREATE TABLE account_journal (
			id serial PRIMARY KEY, name text, code text, type text,
			default_account_id bigint, company_id bigint, active boolean);
		CREATE TABLE account_move (id bigint PRIMARY KEY);
		CREATE TABLE ir_sequence (
			id serial PRIMARY KEY, name text, code text, prefix text, suffix text,
			padding integer, number_next bigint, number_increment bigint, active boolean);
		INSERT INTO res_company (id) VALUES (1);
		INSERT INTO account_account_type (id, type) VALUES
			(1, 'receivable'), (2, 'payable'), (3, 'liquidity'), (4, 'current_assets');
	`)

	hasTable := func() bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.tables
			 WHERE table_schema = $1 AND table_name = 'account_payment')`, schema).Scan(&exists); err != nil {
			t.Fatalf("check account_payment table: %v", err)
		}
		return exists
	}

	if hasTable() {
		t.Fatal("account_payment exists before the migration")
	}

	up, err := os.ReadFile("migrations/000004_account_payment.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	if !hasTable() {
		t.Fatal("account_payment missing after the up migration")
	}

	// The migration seeds the chart and journal a payment needs.
	assertSeededPaymentAccount(t, tx, "101403", "Outstanding Receipts", "current_assets", true)
	assertSeededPaymentAccount(t, tx, "101404", "Outstanding Payments", "current_assets", true)
	assertSeededPaymentAccount(t, tx, "121000", "Account Receivable", "receivable", true)
	assertSeededPaymentAccount(t, tx, "211000", "Account Payable", "payable", true)
	assertSeededPaymentAccount(t, tx, "101401", "Bank", "liquidity", false)

	var journalCount int
	var journalType string
	var journalCompany int
	var journalAccount int
	if err := tx.QueryRow(ctx,
		`SELECT count(*), min(type), min(company_id), min(default_account_id)
		 FROM account_journal WHERE code = 'BNK1' AND name = 'Bank'`).
		Scan(&journalCount, &journalType, &journalCompany, &journalAccount); err != nil {
		t.Fatalf("read BNK1 journal: %v", err)
	}
	if journalCount != 1 || journalType != "bank" || journalCompany != 1 {
		t.Fatalf("BNK1 journal = count %d type %q company %d, want 1 bank company 1", journalCount, journalType, journalCompany)
	}
	var bankAccountID int
	if err := tx.QueryRow(ctx, `SELECT id FROM account_account WHERE code = '101401'`).Scan(&bankAccountID); err != nil {
		t.Fatalf("read bank account: %v", err)
	}
	if journalAccount != bankAccountID {
		t.Errorf("BNK1 default_account_id = %d, want the 101401 account %d", journalAccount, bankAccountID)
	}

	var seqCount int
	var seqPrefix string
	var seqPadding int
	if err := tx.QueryRow(ctx,
		`SELECT count(*), min(prefix), min(padding) FROM ir_sequence WHERE code = 'account.payment.bank'`).
		Scan(&seqCount, &seqPrefix, &seqPadding); err != nil {
		t.Fatalf("read payment sequence: %v", err)
	}
	if seqCount != 1 || seqPrefix != "%(year)s/" || seqPadding != 5 {
		t.Fatalf("payment sequence = count %d prefix %q padding %d, want 1 %q 5", seqCount, seqPrefix, seqPadding, "%(year)s/")
	}

	// Re-applying the migration must not duplicate the seeds.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM account_journal WHERE code = 'BNK1'`).Scan(&journalCount); err != nil {
		t.Fatalf("recount BNK1 journal: %v", err)
	}
	if journalCount != 1 {
		t.Errorf("BNK1 journals after re-applying = %d, want 1", journalCount)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM ir_sequence WHERE code = 'account.payment.bank'`).Scan(&seqCount); err != nil {
		t.Fatalf("recount payment sequence: %v", err)
	}
	if seqCount != 1 {
		t.Errorf("payment sequences after re-applying = %d, want 1", seqCount)
	}

	down, err := os.ReadFile("migrations/000004_account_payment.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if hasTable() {
		t.Error("account_payment still present after the down migration")
	}
	for _, code := range []string{"101403", "101404", "121000", "211000", "101401"} {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM account_account WHERE code = $1`, code).Scan(&count); err != nil {
			t.Fatalf("recount account %s: %v", code, err)
		}
		if count != 0 {
			t.Errorf("account %s still present after the down migration", code)
		}
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM account_journal WHERE code = 'BNK1'`).Scan(&journalCount); err != nil {
		t.Fatalf("recount BNK1 after down: %v", err)
	}
	if journalCount != 0 {
		t.Errorf("BNK1 journal still present after the down migration")
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM ir_sequence WHERE code = 'account.payment.bank'`).Scan(&seqCount); err != nil {
		t.Fatalf("recount payment sequence after down: %v", err)
	}
	if seqCount != 0 {
		t.Errorf("payment sequence still present after the down migration")
	}
}

func assertSeededPaymentAccount(t *testing.T, tx pgx.Tx, code, name, internalType string, reconcile bool) {
	t.Helper()
	var gotName, gotType string
	var gotReconcile bool
	if err := tx.QueryRow(context.Background(),
		`SELECT name, internal_type, reconcile FROM account_account WHERE code = $1`, code).
		Scan(&gotName, &gotType, &gotReconcile); err != nil {
		t.Fatalf("read seeded account %s: %v", code, err)
	}
	if gotName != name || gotType != internalType || gotReconcile != reconcile {
		t.Errorf("account %s = (%q, %q, %v), want (%q, %q, %v)", code, gotName, gotType, gotReconcile, name, internalType, reconcile)
	}
}

func payMigExec(t *testing.T, pool *db.Pool, sql string, args ...interface{}) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}
