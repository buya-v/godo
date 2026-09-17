package sales

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestSaleOrderLineQtyDeliveredMethodMigration applies migration 000015, which
// adds the stored sale.order.line.qty_delivered_method selection column and
// backfills it from the product type. It runs in throwaway schemas inside a
// transaction that rolls back, so the shared test database is untouched.
//
// Two schemas are exercised: one whose sale_order_line predates the column, and
// one that already carries it, proving the ADD COLUMN IF NOT EXISTS is
// idempotent. The backfill assigns 'stock_move' to a line whose product is not a
// service and 'manual' to a service line and to a line with no product, which is
// the rule the reference's sale_stock override encodes for the only two branches
// godo implements.
func TestSaleOrderLineQtyDeliveredMethodMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	up, err := os.ReadFile("migrations/000015_sale_order_line_qty_delivered_method.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := os.ReadFile("migrations/000015_sale_order_line_qty_delivered_method.down.sql")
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
			schema := fmt.Sprintf("saleqdm_%d", time.Now().UnixNano())
			if _, err := tx.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
				t.Fatalf("create schema: %v", err)
			}
			if _, err := tx.Exec(ctx, `SET LOCAL search_path TO `+schema); err != nil {
				t.Fatalf("set search_path: %v", err)
			}
			lineDDL := `CREATE TABLE sale_order_line (id serial PRIMARY KEY, product_id integer)`
			if scenario.preexisting {
				lineDDL = `CREATE TABLE sale_order_line (id serial PRIMARY KEY, product_id integer, qty_delivered_method varchar(50))`
			}
			if _, err := tx.Exec(ctx, lineDDL); err != nil {
				t.Fatalf("create sale_order_line: %v", err)
			}
			if _, err := tx.Exec(ctx,
				`CREATE TABLE product_product (id serial PRIMARY KEY, type varchar(20))`); err != nil {
				t.Fatalf("create product_product: %v", err)
			}

			hasColumn := func() bool {
				t.Helper()
				var exists bool
				if err := tx.QueryRow(ctx,
					`SELECT EXISTS (SELECT 1 FROM information_schema.columns
					 WHERE table_schema = $1 AND table_name = 'sale_order_line' AND column_name = 'qty_delivered_method')`,
					schema).Scan(&exists); err != nil {
					t.Fatalf("check qty_delivered_method column: %v", err)
				}
				return exists
			}

			var consuProduct, serviceProduct, consuLine, serviceLine, noProductLine int64
			if err := tx.QueryRow(ctx,
				`INSERT INTO product_product (type) VALUES ('consu') RETURNING id`).Scan(&consuProduct); err != nil {
				t.Fatalf("insert consu product: %v", err)
			}
			if err := tx.QueryRow(ctx,
				`INSERT INTO product_product (type) VALUES ('service') RETURNING id`).Scan(&serviceProduct); err != nil {
				t.Fatalf("insert service product: %v", err)
			}
			if err := tx.QueryRow(ctx,
				`INSERT INTO sale_order_line (product_id) VALUES ($1) RETURNING id`, consuProduct).Scan(&consuLine); err != nil {
				t.Fatalf("insert consu line: %v", err)
			}
			if err := tx.QueryRow(ctx,
				`INSERT INTO sale_order_line (product_id) VALUES ($1) RETURNING id`, serviceProduct).Scan(&serviceLine); err != nil {
				t.Fatalf("insert service line: %v", err)
			}
			if err := tx.QueryRow(ctx,
				`INSERT INTO sale_order_line (product_id) VALUES (NULL) RETURNING id`).Scan(&noProductLine); err != nil {
				t.Fatalf("insert no-product line: %v", err)
			}

			if _, err := tx.Exec(ctx, string(up)); err != nil {
				t.Fatalf("apply up migration: %v", err)
			}
			if !hasColumn() {
				t.Fatal("sale_order_line.qty_delivered_method missing after the up migration")
			}
			// Re-applying must be safe and must not change the backfilled values.
			if _, err := tx.Exec(ctx, string(up)); err != nil {
				t.Fatalf("apply up migration a second time: %v", err)
			}

			readMethod := func(id int64) string {
				t.Helper()
				var got *string
				if err := tx.QueryRow(ctx,
					`SELECT qty_delivered_method FROM sale_order_line WHERE id = $1`, id).Scan(&got); err != nil {
					t.Fatalf("read qty_delivered_method for line %d: %v", id, err)
				}
				if got == nil {
					return ""
				}
				return *got
			}
			if got := readMethod(consuLine); got != "stock_move" {
				t.Errorf("consu line backfilled %q, want stock_move", got)
			}
			if got := readMethod(serviceLine); got != "manual" {
				t.Errorf("service line backfilled %q, want manual", got)
			}
			if got := readMethod(noProductLine); got != "manual" {
				t.Errorf("no-product line backfilled %q, want manual", got)
			}

			if _, err := tx.Exec(ctx, string(down)); err != nil {
				t.Fatalf("apply down migration: %v", err)
			}
			if hasColumn() {
				t.Error("sale_order_line.qty_delivered_method still present after the down migration")
			}
			if _, err := tx.Exec(ctx, string(down)); err != nil {
				t.Fatalf("apply down migration a second time: %v", err)
			}
		})
	}
}
