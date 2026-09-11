package sales

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

func createTables(t *testing.T, pool *db.Pool) {
	ctx := context.Background()
	// Drop and recreate to ensure correct schema (state column, etc.)
	setup := `
		DROP TABLE IF EXISTS sale_order_line CASCADE;
		DROP TABLE IF EXISTS sale_order CASCADE;
		CREATE TABLE sale_order (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			partner_id INTEGER,
			date_order TIMESTAMP,
			state VARCHAR(50),
			amount_untaxed FLOAT,
			amount_tax FLOAT,
			amount_total FLOAT,
			user_id INTEGER,
			note TEXT,
			company_id INTEGER,
			create_date TIMESTAMP DEFAULT NOW(),
			write_date TIMESTAMP DEFAULT NOW()
		);
		CREATE TABLE sale_order_line (
			id SERIAL PRIMARY KEY,
			order_id INTEGER REFERENCES sale_order(id),
			product_id INTEGER,
			name VARCHAR(255),
			product_uom_qty FLOAT,
			price_unit FLOAT,
			discount FLOAT,
			price_subtotal FLOAT,
			price_tax FLOAT,
			price_total FLOAT,
			company_id INTEGER,
			create_date TIMESTAMP DEFAULT NOW(),
			write_date TIMESTAMP DEFAULT NOW()
		);
	`
	if _, err := pool.Exec(ctx, setup); err != nil {
		t.Fatalf("Failed to create tables: %v", err)
	}
}

func TestSalesOrderLineComputation(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	createTables(t, pool)

	ctx := context.Background()
	reg := registry.GetRegistry()
	recomputeMgr := computed.NewRecomputeManager(pool)

	// Create Environment
	e := env.New(ctx, pool, 1) // User ID 1 (superuser usually)
	ctx = env.WithEnv(ctx, e)

	// Create Sale Order
	orderVals := map[string]interface{}{
		"name":  "SO001",
		"state": "draft",
	}

	orderID, err := operations.Create(ctx, pool, reg, recomputeMgr, nil, "sale.order", "sale_order", orderVals)
	if err != nil {
		t.Fatalf("Failed to create sale order: %v", err)
	}

	// Create two lines:
	//   line 1: qty 2 * price_unit 10, no discount   -> subtotal 20
	//   line 2: qty 2 * price_unit 100, discount 10% -> subtotal 180
	// The reference (sale.order.line._compute_amount) reports 180 for line 2,
	// and 0 tax because godo has no tax model.
	type lineCase struct {
		qty      float64
		price    float64
		discount float64
		subtotal float64
	}
	cases := []lineCase{
		{qty: 2, price: 10, discount: 0, subtotal: 20},
		{qty: 2, price: 100, discount: 10, subtotal: 180},
	}
	for i, tc := range cases {
		lineVals := map[string]interface{}{
			"order_id":        orderID,
			"name":            "Test Product",
			"product_uom_qty": tc.qty,
			"price_unit":      tc.price,
			"discount":        tc.discount,
		}
		lineID, err := operations.Create(ctx, pool, reg, recomputeMgr, nil, "sale.order.line", "sale_order_line", lineVals)
		if err != nil {
			t.Fatalf("case %d: failed to create sale order line: %v", i, err)
		}

		var subtotal, tax, total float64
		err = pool.QueryRow(ctx,
			"SELECT price_subtotal, price_tax, price_total FROM sale_order_line WHERE id = $1", lineID).
			Scan(&subtotal, &tax, &total)
		if err != nil {
			t.Fatalf("case %d: failed to read line amounts: %v", i, err)
		}
		if subtotal != tc.subtotal {
			t.Errorf("case %d: price_subtotal = %v, want %v", i, subtotal, tc.subtotal)
		}
		if tax != 0 {
			t.Errorf("case %d: price_tax = %v, want 0 (no tax model)", i, tax)
		}
		if total != tc.subtotal {
			t.Errorf("case %d: price_total = %v, want %v (subtotal + 0 tax)", i, total, tc.subtotal)
		}
	}

	// Order totals are the sums over both lines: 20 + 180 = 200 untaxed,
	// 0 tax, 200 total.
	var untaxed, orderTax, orderTotal float64
	err = pool.QueryRow(ctx,
		"SELECT amount_untaxed, amount_tax, amount_total FROM sale_order WHERE id = $1", orderID).
		Scan(&untaxed, &orderTax, &orderTotal)
	if err != nil {
		t.Fatalf("Failed to read order amounts: %v", err)
	}
	if untaxed != 200.0 {
		t.Errorf("Expected amount_untaxed to be 200.0, got %f", untaxed)
	}
	if orderTax != 0.0 {
		t.Errorf("Expected amount_tax to be 0.0 (no tax model), got %f", orderTax)
	}
	if orderTotal != 200.0 {
		t.Errorf("Expected amount_total to be 200.0, got %f", orderTotal)
	}
}
