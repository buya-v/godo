package product

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestDefaultProductListPrice pins the hook's contract without a database:
// the reference's default is written only when the client omitted the field.
func TestDefaultProductListPrice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		label string
		start map[string]interface{}
		want  interface{}
	}{
		{"omitted gets the reference default", map[string]interface{}{"name": "Widget"}, 1.0},
		{"explicit price is preserved", map[string]interface{}{"name": "Widget", "list_price": 5.5}, 5.5},
		{"explicit zero is preserved", map[string]interface{}{"name": "Widget", "list_price": 0.0}, 0.0},
	}
	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			if err := defaultProductListPrice(context.Background(), nil, nil, tt.start); err != nil {
				t.Fatalf("defaultProductListPrice returned error: %v", err)
			}
			if got := tt.start["list_price"]; got != tt.want {
				t.Errorf("list_price = %#v, want %#v", got, tt.want)
			}
		})
	}
}

// ensureProductTable returns a cleanup function for the minimal
// product.product table the create-defaults hook needs. The shared test
// database is not owned by this package: another package may already have
// created the real (module) table, so create only when absent and drop only
// what this test created.
func ensureProductTable(t *testing.T, pool *db.Pool) func() {
	t.Helper()
	ctx := context.Background()

	var exists bool
	if err := pool.QueryRow(ctx,
		`SELECT to_regclass('public.product_product') IS NOT NULL`).Scan(&exists); err != nil {
		t.Fatalf("check product_product: %v", err)
	}
	if exists {
		return func() {}
	}
	if _, err := pool.Exec(ctx, `
		CREATE TABLE product_product (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			list_price NUMERIC(10, 2) DEFAULT 0.0,
			standard_price NUMERIC(10, 2) DEFAULT 0.0,
			default_code VARCHAR(255),
			-- product migration 000002; sale.order.line name defaults read it.
			description_sale TEXT,
			create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`); err != nil {
		t.Fatalf("create product_product: %v", err)
	}
	return func() {
		_, _ = pool.Exec(context.Background(), `DROP TABLE IF EXISTS product_product CASCADE`)
	}
}

// TestProductListPriceCreateDefault exercises the wiring end to end: a
// product.product created through the ORM with only a name must store
// list_price 1.0 (the reference default) and standard_price 0.0 (the
// reference has no default for it).
func TestProductListPriceCreateDefault(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	t.Cleanup(ensureProductTable(t, pool))

	ctx := context.Background()
	reg := registry.GetRegistry()
	recomputeMgr := computed.NewRecomputeManager(pool)

	create := func(t *testing.T, values map[string]interface{}) (int64, float64, float64) {
		t.Helper()
		id, err := operations.Create(ctx, pool, reg, recomputeMgr, nil, "product.product", "product_product", values)
		if err != nil {
			t.Fatalf("create product.product: %v", err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM product_product WHERE id = $1`, id)
		})
		var listPrice, standardPrice float64
		if err := pool.QueryRow(ctx,
			`SELECT list_price::float8, standard_price::float8 FROM product_product WHERE id = $1`, id).
			Scan(&listPrice, &standardPrice); err != nil {
			t.Fatalf("read product prices: %v", err)
		}
		return id, listPrice, standardPrice
	}

	t.Run("name only", func(t *testing.T) {
		_, listPrice, standardPrice := create(t, map[string]interface{}{"name": "ZQ7Price-NameOnly"})
		if listPrice != 1.0 {
			t.Errorf("list_price = %v, want the reference default 1.0", listPrice)
		}
		if standardPrice != 0.0 {
			t.Errorf("standard_price = %v, want 0.0 (the reference has no default)", standardPrice)
		}
	})

	t.Run("explicit price preserved", func(t *testing.T) {
		_, listPrice, _ := create(t, map[string]interface{}{"name": "ZQ7Price-Explicit", "list_price": 7.5})
		if listPrice != 7.5 {
			t.Errorf("list_price = %v, want the caller's 7.5", listPrice)
		}
	})

	t.Run("explicit zero preserved", func(t *testing.T) {
		_, listPrice, _ := create(t, map[string]interface{}{"name": "ZQ7Price-Zero", "list_price": 0.0})
		if listPrice != 0.0 {
			t.Errorf("list_price = %v, want the caller's 0.0", listPrice)
		}
	})
}
