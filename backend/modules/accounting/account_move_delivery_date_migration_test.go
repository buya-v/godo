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

// TestAccountMoveDeliveryDateMigration applies migration 000020, which adds the
// stored account.move.delivery_date Date the invoice's sale orders' effective
// date is carried onto (APP-ACC-001m). It runs in a throwaway schema inside a
// transaction that rolls back, so the shared test database is untouched.
func TestAccountMoveDeliveryDateMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctmovedeliverydate_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	payMigExec(t, txPool, `CREATE TABLE account_move (id serial PRIMARY KEY);`)

	hasColumn := func() bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.columns
			 WHERE table_schema = $1 AND table_name = 'account_move' AND column_name = 'delivery_date' AND data_type = 'date')`,
			schema).Scan(&exists); err != nil {
			t.Fatalf("check delivery_date column: %v", err)
		}
		return exists
	}

	if hasColumn() {
		t.Fatal("account_move already carries delivery_date before the migration")
	}

	up, err := os.ReadFile("migrations/000020_account_move_delivery_date.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	if !hasColumn() {
		t.Fatal("account_move.delivery_date DATE column missing after the up migration")
	}

	// A date round-trips and a timestamp truncates to its date part, the rule
	// sale_stock applies when it copies a Datetime effective_date onto the
	// Date delivery_date.
	var moveID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO account_move (delivery_date) VALUES ('2026-09-17'::date) RETURNING id`).Scan(&moveID); err != nil {
		t.Fatalf("insert move with delivery_date: %v", err)
	}
	var got time.Time
	if err := tx.QueryRow(ctx,
		`SELECT delivery_date FROM account_move WHERE id = $1`, moveID).Scan(&got); err != nil {
		t.Fatalf("read move delivery_date: %v", err)
	}
	if want := "2026-09-17"; got.Format("2006-01-02") != want {
		t.Errorf("account_move.delivery_date = %q, want %q", got.Format("2006-01-02"), want)
	}
	if _, err := tx.Exec(ctx, `UPDATE account_move SET delivery_date = '2026-09-17 05:55:38'::timestamp::date WHERE id = $1`, moveID); err != nil {
		t.Fatalf("truncate effective_date onto delivery_date: %v", err)
	}

	// Re-applying the migration must be safe and leave the row unchanged.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}
	if err := tx.QueryRow(ctx,
		`SELECT delivery_date FROM account_move WHERE id = $1`, moveID).Scan(&got); err != nil {
		t.Fatalf("read move delivery_date after re-applying: %v", err)
	}
	if want := "2026-09-17"; got.Format("2006-01-02") != want {
		t.Errorf("account_move.delivery_date after re-applying = %q, want %q", got.Format("2006-01-02"), want)
	}

	down, err := os.ReadFile("migrations/000020_account_move_delivery_date.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if hasColumn() {
		t.Error("account_move.delivery_date still present after the down migration")
	}
}

// TestAccountMoveDeliveryDateViewMigration applies migration 000021, which
// makes an already-installed account.move form name delivery_date beside the
// order-carried incoterm_location. It runs in a throwaway schema inside a
// transaction that rolls back, so the shared test database is untouched.
func TestAccountMoveDeliveryDateViewMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctmovedeliverydateview_%d", time.Now().UnixNano())
	payMigExec(t, txPool, `CREATE SCHEMA `+schema)
	payMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	payMigExec(t, txPool, `CREATE TABLE ir_ui_view (
		id serial PRIMARY KEY,
		model text,
		type text,
		name text,
		arch text,
		write_date timestamp
	)`)
	payMigExec(t, txPool, `INSERT INTO ir_ui_view (id, model, type, name, arch) VALUES
		(1, 'account.move', 'form', 'account.move.form',
		 '<form><field name="incoterm_location"/></form>'),
		(2, 'res.partner', 'form', 'Partners Form', '<form><field name="name"/></form>')`)

	up, err := os.ReadFile("migrations/000021_account_move_delivery_date_views.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}

	archOf := func(id int64) string {
		t.Helper()
		var arch string
		if err := tx.QueryRow(ctx, `SELECT arch FROM ir_ui_view WHERE id = $1`, id).Scan(&arch); err != nil {
			t.Fatalf("read arch of ir_ui_view %d: %v", id, err)
		}
		return arch
	}
	if got := archOf(1); !strings.Contains(got, `<field name="delivery_date"/>`) {
		t.Errorf("account.move form arch %q does not name delivery_date after the up migration", got)
	}
	if got := archOf(2); strings.Contains(got, "delivery_date") {
		t.Errorf("a different model's form arch was changed: %q", got)
	}

	// Re-applying must be safe: the field is not duplicated.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}
	if got := archOf(1); strings.Count(got, `<field name="delivery_date"/>`) != 1 {
		t.Errorf("delivery_date appears %d times in the account.move form arch, want 1: %q",
			strings.Count(got, `<field name="delivery_date"/>`), got)
	}

	down, err := os.ReadFile("migrations/000021_account_move_delivery_date_views.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if got := archOf(1); strings.Contains(got, "delivery_date") {
		t.Errorf("account.move form arch still names delivery_date after the down migration: %q", got)
	}
}
