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
			price_subtotal FLOAT,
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

	// Create Sale Order Line
	// product_uom_qty=2, price_unit=10 -> price_subtotal should be 20
	lineVals := map[string]interface{}{
		"order_id":        orderID,
		"name":            "Test Product",
		"product_uom_qty": 2.0,
		"price_unit":      10.0,
	}

	lineID, err := operations.Create(ctx, pool, reg, recomputeMgr, nil, "sale.order.line", "sale_order_line", lineVals)
	if err != nil {
		t.Fatalf("Failed to create sale order line: %v", err)
	}

	// Check line subtotal
	var subtotal float64
	err = pool.QueryRow(ctx, "SELECT price_subtotal FROM sale_order_line WHERE id = $1", lineID).Scan(&subtotal)
	if err != nil {
		t.Fatalf("Failed to read price_subtotal: %v", err)
	}

	if subtotal != 20.0 {
		t.Errorf("Expected price_subtotal to be 20.0, got %f", subtotal)
	}

	// Check order untaxed amount
	var untaxed float64
	err = pool.QueryRow(ctx, "SELECT amount_untaxed FROM sale_order WHERE id = $1", orderID).Scan(&untaxed)
	if err != nil {
		t.Fatalf("Failed to read amount_untaxed: %v", err)
	}

	if untaxed != 20.0 {
		t.Errorf("Expected amount_untaxed to be 20.0, got %f", untaxed)
	}
}
