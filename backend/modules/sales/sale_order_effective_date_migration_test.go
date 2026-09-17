package sales

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestSaleOrderEffectiveDateMigration applies migration 000014, which adds the
// stored sale.order.effective_date column sale_stock maintains from an order's
// completed deliveries. It runs in throwaway schemas inside a transaction that
// rolls back, so the shared test database is untouched.
//
// Two schemas are exercised: one whose sale_order predates the column, and one
// that already carries it, proving the ADD COLUMN IF NOT EXISTS is idempotent
// both when migration 000014 is re-applied and when the column already exists.
func TestSaleOrderEffectiveDateMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	up, err := os.ReadFile("migrations/000014_sale_order_effective_date.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := os.ReadFile("migrations/000014_sale_order_effective_date.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}

	scenarios := []struct {
		name        string
		preexisting bool
	}{
		{"fresh", false},
		{"column-already-present", true},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			schema := fmt.Sprintf("saleeffdate_%d", time.Now().UnixNano())
			if _, err := tx.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
				t.Fatalf("create schema: %v", err)
			}
			if _, err := tx.Exec(ctx, `SET LOCAL search_path TO `+schema); err != nil {
				t.Fatalf("set search_path: %v", err)
			}
			saleOrderDDL := `CREATE TABLE sale_order (id serial PRIMARY KEY)`
			if scenario.preexisting {
				saleOrderDDL = `CREATE TABLE sale_order (id serial PRIMARY KEY, effective_date timestamp)`
			}
			if _, err := tx.Exec(ctx, saleOrderDDL); err != nil {
				t.Fatalf("create sale_order: %v", err)
			}

			hasColumn := func() bool {
				t.Helper()
				var exists bool
				if err := tx.QueryRow(ctx,
					`SELECT EXISTS (SELECT 1 FROM information_schema.columns
					 WHERE table_schema = $1 AND table_name = 'sale_order' AND column_name = 'effective_date')`,
					schema).Scan(&exists); err != nil {
					t.Fatalf("check effective_date column: %v", err)
				}
				return exists
			}
			var orderID int64
			if err := tx.QueryRow(ctx,
				`INSERT INTO sale_order DEFAULT VALUES RETURNING id`).Scan(&orderID); err != nil {
				t.Fatalf("insert order: %v", err)
			}

			if _, err := tx.Exec(ctx, string(up)); err != nil {
				t.Fatalf("apply up migration: %v", err)
			}
			if !hasColumn() {
				t.Fatal("sale_order.effective_date missing after the up migration")
			}
			// Re-applying must be safe, and the pre-existing row keeps its unset
			// value (the migration only adds the column, it does not backfill).
			if _, err := tx.Exec(ctx, string(up)); err != nil {
				t.Fatalf("apply up migration a second time: %v", err)
			}
			if _, err := tx.Exec(ctx,
				`UPDATE sale_order SET effective_date = '2026-01-01 08:00:00' WHERE id = $1`, orderID); err != nil {
				t.Fatalf("write effective_date: %v", err)
			}
			var got *time.Time
			if err := tx.QueryRow(ctx,
				`SELECT effective_date FROM sale_order WHERE id = $1`, orderID).Scan(&got); err != nil {
				t.Fatalf("read effective_date after the up migration: %v", err)
			}
			if got == nil || got.Format("2006-01-02 15:04:05") != "2026-01-01 08:00:00" {
				t.Fatalf("effective_date read back %v, want 2026-01-01 08:00:00", got)
			}

			if _, err := tx.Exec(ctx, string(down)); err != nil {
				t.Fatalf("apply down migration: %v", err)
			}
			if hasColumn() {
				t.Error("sale_order.effective_date still present after the down migration")
			}
			// The down migration is idempotent too.
			if _, err := tx.Exec(ctx, string(down)); err != nil {
				t.Fatalf("apply down migration a second time: %v", err)
			}
		})
	}
}
