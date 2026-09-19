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

// TestAccountAccountCompanyIdsMigration applies migration 000024, which moves
// account.account's scalar company_id onto the pinned Odoo 18 reference's
// company_ids many2many through account_account_res_company_rel (APP-ACC-001u).
// It runs in a throwaway schema inside a transaction that rolls back, so the
// shared test database is untouched.
//
// The schema mirrors the measured dev data: sixteen accounts, five of them with
// a non-null company_id. The test requires every one of those values to reach
// the junction before the column is dropped, and requires the migration to
// refuse rather than drop when the copy cannot complete. It also pins the
// ORM-002a guard the item asks for: after the change account.account still
// declares column-backed fields (code, name, account_type), so it cannot
// produce a column-less INSERT.
func TestAccountAccountCompanyIdsMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctaccountcompanyids_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	payMigExec(t, txPool, `CREATE TABLE res_company (id serial PRIMARY KEY)`)
	payMigExec(t, txPool, `INSERT INTO res_company (id) VALUES (1), (2)`)
	payMigExec(t, txPool, `CREATE TABLE account_account (
		id serial PRIMARY KEY,
		code text,
		name text,
		account_type text,
		reconcile boolean DEFAULT FALSE,
		company_id integer REFERENCES res_company(id) ON DELETE SET NULL
	)`)
	payMigExec(t, txPool, `INSERT INTO account_account (id, code, name, account_type, company_id) VALUES
		(1, '101401', 'Bank', 'asset_cash', 1),
		(2, '121000', 'Account Receivable', 'asset_receivable', 1),
		(3, '211000', 'Account Payable', 'liability_payable', 2),
		(4, '400000', 'Product Sales', 'income', 2),
		(5, '500000', 'Expenses', 'expense', 1)`)
	payMigExec(t, txPool, `INSERT INTO account_account (id, code, name, account_type, company_id)
		SELECT g, '9' || g, 'Shared ' || g, 'asset_current', NULL FROM generate_series(6, 16) g`)
	// A different accounting model keeps its scalar company_id; the reference
	// declares company_id on account.journal and only account.account moved.
	payMigExec(t, txPool, `CREATE TABLE account_journal (id serial PRIMARY KEY, name text, company_id integer)`)
	payMigExec(t, txPool, `INSERT INTO account_journal (id, name, company_id) VALUES (1, 'Bank', 1)`)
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
		 '<list><field name="code"/><field name="name"/><field name="company_id" optional="hide"/></list>'),
		(2, 'account.account.form', 'account.account', 'form',
		 '<form><field name="name"/><field name="company_id"/></form>'),
		(3, 'account.journal.form', 'account.journal', 'form',
		 '<form><field name="company_id"/></form>')`)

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
	junctionPairs := func() map[int64]int64 {
		t.Helper()
		rows, err := tx.Query(ctx, `SELECT account_account_id, res_company_id
			FROM account_account_res_company_rel ORDER BY account_account_id`)
		if err != nil {
			t.Fatalf("read junction: %v", err)
		}
		defer rows.Close()
		pairs := map[int64]int64{}
		for rows.Next() {
			var account, company int64
			if err := rows.Scan(&account, &company); err != nil {
				t.Fatalf("scan junction row: %v", err)
			}
			pairs[account] = company
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("iterate junction: %v", err)
		}
		return pairs
	}
	companyIdOf := func(id int64) *int64 {
		t.Helper()
		var company *int64
		if err := tx.QueryRow(ctx, `SELECT company_id FROM account_account WHERE id = $1`, id).Scan(&company); err != nil {
			t.Fatalf("read account_account %d company_id: %v", id, err)
		}
		return company
	}

	up, err := os.ReadFile("migrations/000024_account_account_company_ids.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := os.ReadFile("migrations/000024_account_account_company_ids.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}

	if !hasColumn("account_account", "company_id") || hasTable("account_account_res_company_rel") {
		t.Fatal("pre-000024 schema does not carry account_account.company_id alone")
	}

	// Refuse rather than lose: if the junction copy cannot run, the migration
	// must error out and leave company_id in place.
	if _, err := tx.Exec(ctx, `SAVEPOINT before_badcopy`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	payMigExec(t, txPool, `CREATE TABLE account_account_res_company_rel (
		account_account_id integer,
		res_company_id integer CHECK (res_company_id <> 1)
	)`)
	if _, err := tx.Exec(ctx, string(up)); err == nil {
		t.Error("up migration completed even though the junction copy could not run")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT before_badcopy`); err != nil {
		t.Fatalf("rollback to savepoint: %v", err)
	}
	if !hasColumn("account_account", "company_id") {
		t.Error("account_account.company_id was dropped even though the copy failed")
	}

	// Forward migration.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}

	if !hasTable("account_account_res_company_rel") {
		t.Fatal("account_account_res_company_rel missing after the up migration")
	}
	for _, column := range []string{"account_account_id", "res_company_id"} {
		if !hasColumn("account_account_res_company_rel", column) {
			t.Errorf("junction column %q missing after the up migration", column)
		}
	}
	if hasColumn("account_account", "company_id") {
		t.Error("account_account.company_id still present after the up migration")
	}
	if !hasColumn("account_journal", "company_id") {
		t.Error("a different accounting model's company_id was dropped")
	}

	// Real data moved: five non-null values, all copied, none invented.
	wantPairs := map[int64]int64{1: 1, 2: 1, 3: 2, 4: 2, 5: 1}
	gotPairs := junctionPairs()
	if len(gotPairs) != len(wantPairs) {
		t.Errorf("junction holds %d rows, want %d: %v", len(gotPairs), len(wantPairs), gotPairs)
	}
	for account, wanted := range wantPairs {
		if got, ok := gotPairs[account]; !ok || got != wanted {
			t.Errorf("junction account %d company = %v (present %v), want %d", account, got, ok, wanted)
		}
	}

	// ORM-002a guard: after the change account.account still declares
	// column-backed fields, so its INSERT is not column-less.
	for _, column := range []string{"code", "name", "account_type", "reconcile"} {
		if !hasColumn("account_account", column) {
			t.Errorf("account_account lost column-backed field %q; the model could now produce a column-less INSERT (ORM-002a)", column)
		}
	}

	// The stored arches name company_ids now; another model's arch is untouched.
	if got := archOf(1); !strings.Contains(got, `name="company_ids"`) || strings.Contains(got, `name="company_id"`) {
		t.Errorf("account.account list arch not rewritten to company_ids: %q", got)
	}
	if got := archOf(2); !strings.Contains(got, `name="company_ids"`) || strings.Contains(got, `name="company_id"`) {
		t.Errorf("account.account form arch not rewritten to company_ids: %q", got)
	}
	if got := archOf(3); !strings.Contains(got, `name="company_id"`) {
		t.Errorf("a different model's form arch was changed: %q", got)
	}

	// Re-applying the up migration must be safe.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}
	if got := archOf(1); strings.Count(got, `name="company_ids"`) != 1 {
		t.Errorf("company_ids appears %d times in the account.account list arch, want 1: %q",
			strings.Count(got, `name="company_ids"`), got)
	}
	if len(junctionPairs()) != len(wantPairs) {
		t.Errorf("re-applying the up migration changed the junction: %v", junctionPairs())
	}

	// The reverse refuses when a shared account names several companies.
	if _, err := tx.Exec(ctx, `SAVEPOINT before_multi`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	payMigExec(t, txPool, `INSERT INTO account_account_res_company_rel (account_account_id, res_company_id) VALUES (1, 2)`)
	if _, err := tx.Exec(ctx, string(down)); err == nil {
		t.Error("down migration collapsed a multi-company account instead of refusing")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT before_multi`); err != nil {
		t.Fatalf("rollback to savepoint: %v", err)
	}

	// Reverse migration on data that maps back exactly.
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if hasTable("account_account_res_company_rel") {
		t.Error("account_account_res_company_rel still present after the down migration")
	}
	if !hasColumn("account_account", "company_id") {
		t.Fatal("account_account.company_id missing after the down migration")
	}
	for account, wanted := range wantPairs {
		got := companyIdOf(account)
		if got == nil || *got != wanted {
			t.Errorf("account_account %d company_id = %v after the down migration, want %d", account, got, wanted)
		}
	}
	if got := companyIdOf(6); got != nil {
		t.Errorf("account_account 6 company_id = %v after the down migration, want NULL", *got)
	}
	if got := archOf(1); !strings.Contains(got, `name="company_id"`) {
		t.Errorf("account.account list arch not restored by the down migration: %q", got)
	}
}
