package accounting

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestAccountAccountTypeValuesMigration applies migration 000022, which moves
// account.account.internal_type off godo's invented four-value vocabulary
// (current_assets, receivable, payable, liquidity) onto the reference's
// account_type names, and leaves every NULL row NULL. It runs in a throwaway
// schema inside a transaction that rolls back, so the shared test database is
// untouched.
func TestAccountAccountTypeValuesMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctaccounttype_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	payMigExec(t, txPool, `CREATE TABLE account_account (id serial PRIMARY KEY, internal_type text)`)
	payMigExec(t, txPool, `INSERT INTO account_account (id, internal_type) VALUES
		(1, 'current_assets'),
		(2, 'current_assets'),
		(3, 'receivable'),
		(4, 'payable'),
		(5, 'liquidity'),
		(6, NULL),
		(7, 'asset_receivable')`)

	typeOf := func(id int64) *string {
		t.Helper()
		var got *string
		if err := tx.QueryRow(ctx, `SELECT internal_type FROM account_account WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatalf("read internal_type of account %d: %v", id, err)
		}
		return got
	}
	assertType := func(id int64, want *string) {
		t.Helper()
		got := typeOf(id)
		switch {
		case want == nil && got != nil:
			t.Errorf("account %d internal_type = %q, want NULL", id, *got)
		case want != nil && got == nil:
			t.Errorf("account %d internal_type = NULL, want %q", id, *want)
		case want != nil && got != nil && *got != *want:
			t.Errorf("account %d internal_type = %q, want %q", id, *got, *want)
		}
	}

	up, err := os.ReadFile("migrations/000022_account_account_type_values.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}

	// The four measured mappings, plus a NULL that must stay NULL and a value
	// already on the reference vocabulary that must be left alone.
	assertType(1, strPtr("asset_current"))
	assertType(2, strPtr("asset_current"))
	assertType(3, strPtr("asset_receivable"))
	assertType(4, strPtr("liability_payable"))
	assertType(5, strPtr("asset_cash"))
	assertType(6, nil)
	assertType(7, strPtr("asset_receivable"))

	// Re-applying must be idempotent.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}
	assertType(1, strPtr("asset_current"))
	assertType(3, strPtr("asset_receivable"))
	assertType(6, nil)

	down, err := os.ReadFile("migrations/000022_account_account_type_values.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	assertType(1, strPtr("current_assets"))
	assertType(3, strPtr("receivable"))
	assertType(4, strPtr("payable"))
	assertType(5, strPtr("liquidity"))
	assertType(6, nil)
}

func strPtr(s string) *string { return &s }
