package inventory

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestStockPickingSaleIDMigration applies inventory migration 000013, which
// adds stock_picking.sale_id. It runs in a throwaway schema inside a
// transaction that rolls back, so the shared test database is untouched.
// Inventory does not depend on sales, so the sale_order foreign key is added
// only when that table already exists; the test applies the migration twice,
// once without the table and once with it, to pin both branches.
func TestStockPickingSaleIDMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	schema := fmt.Sprintf("stockpickingsaleid_%d", time.Now().UnixNano())
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatalf("exec %q: %v", sql, err)
		}
	}
	exec(`CREATE SCHEMA ` + schema)
	exec(`SET LOCAL search_path TO ` + schema)
	exec(`CREATE TABLE stock_picking (id serial PRIMARY KEY)`)

	hasColumn := func() bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.columns
			 WHERE table_schema = $1 AND table_name = 'stock_picking' AND column_name = 'sale_id')`,
			schema).Scan(&exists); err != nil {
			t.Fatalf("check sale_id column: %v", err)
		}
		return exists
	}
	hasFK := func() bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_constraint c
			 JOIN pg_class t ON t.oid = c.conrelid
			 JOIN pg_namespace n ON n.oid = t.relnamespace
			 WHERE c.conname = 'stock_picking_sale_id_fkey' AND n.nspname = $1)`,
			schema).Scan(&exists); err != nil {
			t.Fatalf("check sale_id fk: %v", err)
		}
		return exists
	}
	hasIndex := func() bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_indexes
			 WHERE schemaname = $1 AND tablename = 'stock_picking' AND indexname = 'idx_stock_picking_sale_id')`,
			schema).Scan(&exists); err != nil {
			t.Fatalf("check sale_id index: %v", err)
		}
		return exists
	}

	up, err := os.ReadFile("migrations/000013_stock_picking_sale_id.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := os.ReadFile("migrations/000013_stock_picking_sale_id.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}

	if hasColumn() {
		t.Fatal("stock_picking already carries sale_id before the migration")
	}

	// Branch 1: inventory alone. The column and index are added; no foreign
	// key because sale_order does not exist yet.
	exec(string(up))
	if !hasColumn() {
		t.Fatal("sale_id column missing after the migration")
	}
	if !hasIndex() {
		t.Fatal("idx_stock_picking_sale_id missing after the migration")
	}
	if hasFK() {
		t.Fatal("sale_order foreign key added although sale_order did not exist")
	}

	// Branch 2: sale_order present. Re-applying adds the guarded foreign key.
	exec(`CREATE TABLE sale_order (id serial PRIMARY KEY)`)
	exec(string(up))
	if !hasFK() {
		t.Fatal("sale_order foreign key missing after re-applying the migration with sale_order present")
	}

	// The down migration removes the index, the constraint and the column.
	exec(string(down))
	if hasColumn() {
		t.Fatal("sale_id column still present after the down migration")
	}
	if hasIndex() {
		t.Fatal("idx_stock_picking_sale_id still present after the down migration")
	}
	if hasFK() {
		t.Fatal("sale_order foreign key still present after the down migration")
	}
}
