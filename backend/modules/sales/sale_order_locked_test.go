package sales

import (
	"context"
	"os"
	"testing"

	"github.com/buya-v/godo/internal/testutil"
)

// Migration 000008 adds sale.order.locked, the stored flag the reference's
// action_lock/action_unlock write and action_cancel reads. createTables builds
// the pre-migration shape (no locked column), so apply the up migration,
// exercise the default and an explicit write, then apply the down migration to
// prove both directions.
func TestSaleOrderLockedMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	createTables(t, pool)

	// Everything runs in a transaction that is rolled back, so the shared test
	// database's sale_order table (recreated by createTables without the column)
	// keeps its shape for later packages.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	hasColumn := func() bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.columns
			 WHERE table_name = 'sale_order' AND column_name = 'locked')`).Scan(&exists); err != nil {
			t.Fatalf("check locked column: %v", err)
		}
		return exists
	}

	if hasColumn() {
		t.Fatal("sale_order.locked exists before the migration; createTables must build the pre-migration shape")
	}

	up, err := os.ReadFile("migrations/000008_sale_order_locked.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	if !hasColumn() {
		t.Fatal("sale_order.locked missing after the up migration")
	}

	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO sale_order (name) VALUES ('ZQ7LOCKED') RETURNING id`).Scan(&id); err != nil {
		t.Fatalf("insert order: %v", err)
	}
	var defaultValue bool
	if err := tx.QueryRow(ctx, `SELECT locked FROM sale_order WHERE id = $1`, id).Scan(&defaultValue); err != nil {
		t.Fatalf("read default locked: %v", err)
	}
	if defaultValue {
		t.Errorf("default locked = true, want false")
	}
	if _, err := tx.Exec(ctx, `UPDATE sale_order SET locked = TRUE WHERE id = $1`, id); err != nil {
		t.Fatalf("set locked: %v", err)
	}
	var writtenValue bool
	if err := tx.QueryRow(ctx, `SELECT locked FROM sale_order WHERE id = $1`, id).Scan(&writtenValue); err != nil {
		t.Fatalf("read written locked: %v", err)
	}
	if !writtenValue {
		t.Errorf("locked = false after UPDATE ... TRUE")
	}

	down, err := os.ReadFile("migrations/000008_sale_order_locked.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if hasColumn() {
		t.Error("sale_order.locked still present after the down migration")
	}
}
