package accounting

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestAccountAccountTypeSurfaceMigration applies migration 000023, which drops
// account.account's dead Odoo 15/16 type surface: user_type_id, internal_type
// (renamed to the Odoo 18 account_type) and the account.account.type model
// (APP-ACC-001t). It runs in a throwaway schema inside a transaction that rolls
// back, so the shared test database is untouched.
func TestAccountAccountTypeSurfaceMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctaccounttypesurface_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	payMigExec(t, txPool, `CREATE TABLE res_users (id serial PRIMARY KEY)`)
	payMigExec(t, txPool, `CREATE TABLE account_account_type (
		id serial PRIMARY KEY,
		name text NOT NULL,
		type text NOT NULL,
		include_initial_balance boolean DEFAULT FALSE
	)`)
	payMigExec(t, txPool, `INSERT INTO account_account_type (id, name, type) VALUES
		(1, 'Receivable', 'receivable'),
		(2, 'Income', 'income'),
		(3, 'Bank and Cash', 'liquidity')`)
	payMigExec(t, txPool, `CREATE TABLE account_account (
		id serial PRIMARY KEY,
		code text,
		name text,
		user_type_id integer REFERENCES account_account_type(id) ON DELETE SET NULL,
		internal_type text,
		reconcile boolean DEFAULT FALSE,
		company_id integer
	)`)
	// Row 4 deliberately disagrees with its user_type_id: the served type after
	// the migration must come from internal_type, proving the two columns were
	// redundant and the account_account_type rows are not the source of it.
	payMigExec(t, txPool, `INSERT INTO account_account (id, code, name, user_type_id, internal_type) VALUES
		(1, '121000', 'Account Receivable', 1, 'asset_receivable'),
		(2, '400000', 'Product Sales', 2, 'income'),
		(3, '101401', 'Bank', 3, 'asset_cash'),
		(4, '999999', 'Unmapped', 2, 'asset_prepayments'),
		(5, '888888', 'No Type', NULL, NULL)`)
	payMigExec(t, txPool, `CREATE TABLE ir_ui_view (
		id serial PRIMARY KEY,
		name text,
		model text,
		type text,
		arch text,
		write_date timestamp
	)`)
	payMigExec(t, txPool, `INSERT INTO ir_ui_view (id, name, model, type, arch) VALUES
		(1, 'account.account.list', 'account.account', 'list',
		 '<list><field name="user_type_id"/><field name="internal_type"/><field name="company_id"/></list>'),
		(2, 'account.account.form', 'account.account', 'form',
		 '<form><field name="user_type_id"/><field name="internal_type"/><field name="company_id"/></form>'),
		(3, 'res.partner.form', 'res.partner', 'form', '<form><field name="name"/></form>')`)

	hasColumn := func(table, column string) bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.columns
			 WHERE table_schema = $1 AND table_name = $2 AND column_name = $3)`,
			schema, table, column).Scan(&exists); err != nil {
			t.Fatalf("check column %s.%s: %v", table, column, err)
		}
		return exists
	}
	hasTable := func(table string) bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.tables
			 WHERE table_schema = $1 AND table_name = $2)`, schema, table).Scan(&exists); err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		return exists
	}
	archOf := func(id int64) string {
		t.Helper()
		var arch string
		if err := tx.QueryRow(ctx, `SELECT arch FROM ir_ui_view WHERE id = $1`, id).Scan(&arch); err != nil {
			t.Fatalf("read arch of ir_ui_view %d: %v", id, err)
		}
		return arch
	}
	typeOf := func(id int64) (string, bool) {
		t.Helper()
		var value *string
		if err := tx.QueryRow(ctx, `SELECT account_type FROM account_account WHERE id = $1`, id).Scan(&value); err != nil {
			t.Fatalf("read account_account %d type: %v", id, err)
		}
		if value == nil {
			return "", false
		}
		return *value, true
	}

	if !hasColumn("account_account", "internal_type") || hasColumn("account_account", "account_type") {
		t.Fatal("pre-000023 account_account does not carry internal_type alone")
	}

	up, err := os.ReadFile("migrations/000023_account_account_type_surface_drop.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}

	if hasColumn("account_account", "internal_type") {
		t.Error("account_account.internal_type still present after the up migration")
	}
	if !hasColumn("account_account", "account_type") {
		t.Error("account_account.account_type missing after the up migration")
	}
	if hasColumn("account_account", "user_type_id") {
		t.Error("account_account.user_type_id still present after the up migration")
	}
	if hasTable("account_account_type") {
		t.Error("account.account.type table still present after the up migration")
	}
	for id, want := range map[int64]string{
		1: "asset_receivable",
		2: "income",
		3: "asset_cash",
		4: "asset_prepayments",
	} {
		if got, ok := typeOf(id); !ok || got != want {
			t.Errorf("account_account %d account_type = %q (present %v), want %q", id, got, ok, want)
		}
	}
	if _, ok := typeOf(5); ok {
		t.Error("account_account 5 account_type is no longer NULL")
	}
	if got := archOf(1); !strings.Contains(got, `name="account_type"`) || strings.Contains(got, "user_type_id") || strings.Contains(got, "internal_type") {
		t.Errorf("account.account list arch not rewritten to account_type: %q", got)
	}
	if got := archOf(2); !strings.Contains(got, `name="account_type"`) || strings.Contains(got, "user_type_id") || strings.Contains(got, "internal_type") {
		t.Errorf("account.account form arch not rewritten to account_type: %q", got)
	}
	if got := archOf(3); !strings.Contains(got, `name="name"`) || strings.Contains(got, "account_type") {
		t.Errorf("a different model's form arch was changed: %q", got)
	}

	// Re-applying the up migration must be safe.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}
	if got := archOf(1); strings.Count(got, `name="account_type"`) != 1 {
		t.Errorf("account_type appears %d times in the account.account list arch, want 1: %q",
			strings.Count(got, `name="account_type"`), got)
	}

	down, err := os.ReadFile("migrations/000023_account_account_type_surface_drop.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}

	if !hasTable("account_account_type") {
		t.Fatal("account.account.type table missing after the down migration")
	}
	var seedCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM account_account_type`).Scan(&seedCount); err != nil {
		t.Fatalf("count account_account_type: %v", err)
	}
	if seedCount != 15 {
		t.Errorf("account_account_type holds %d rows after the down migration, want 15", seedCount)
	}
	if !hasColumn("account_account", "internal_type") || !hasColumn("account_account", "user_type_id") {
		t.Fatal("old account_account columns missing after the down migration")
	}
	if hasColumn("account_account", "account_type") {
		t.Error("account_account.account_type still present after the down migration")
	}
	for id, want := range map[int64]string{
		1: "asset_receivable",
		2: "income",
		3: "asset_cash",
		4: "asset_prepayments",
	} {
		var got *string
		if err := tx.QueryRow(ctx, `SELECT internal_type FROM account_account WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatalf("read account_account %d internal_type: %v", id, err)
		}
		if got == nil || *got != want {
			t.Errorf("account_account %d internal_type = %v, want %q", id, got, want)
		}
	}
	typeNameOf := func(id int64) (string, bool) {
		t.Helper()
		var name *string
		if err := tx.QueryRow(ctx, `SELECT t.type FROM account_account a
			LEFT JOIN account_account_type t ON t.id = a.user_type_id
			WHERE a.id = $1`, id).Scan(&name); err != nil {
			t.Fatalf("read account_account %d user_type_id: %v", id, err)
		}
		if name == nil {
			return "", false
		}
		return *name, true
	}
	if got, ok := typeNameOf(1); !ok || got != "receivable" {
		t.Errorf("account_account 1 user_type_id = %q, want the receivable type", got)
	}
	if got, ok := typeNameOf(3); !ok || got != "liquidity" {
		t.Errorf("account_account 3 user_type_id = %q, want the liquidity type", got)
	}
	if _, ok := typeNameOf(4); ok {
		t.Error("account_account 4 user_type_id was backfilled for an unmapped account_type")
	}
	if got := archOf(1); !strings.Contains(got, `name="user_type_id"`) || !strings.Contains(got, `name="internal_type"`) {
		t.Errorf("account.account list arch not restored by the down migration: %q", got)
	}
}
