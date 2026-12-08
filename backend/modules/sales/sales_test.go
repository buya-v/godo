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
			-- Computed from the company's quotation_validity_days.
			validity_date DATE,
			create_date TIMESTAMP DEFAULT NOW(),
			write_date TIMESTAMP DEFAULT NOW()
		);
		CREATE TABLE sale_order_line (
			id SERIAL PRIMARY KEY,
			order_id INTEGER REFERENCES sale_order(id),
			product_id INTEGER,
			-- name is NOT NULL in the module migration; keeping the test schema
			-- identical is what makes the missing-default regression visible.
			name VARCHAR(255) NOT NULL,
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

// ensureProductTable returns a cleanup function for the minimal
// product.product table the create-defaults hook reads. The shared test
// database is not owned by this package: another package may already have
// created the real (module) table, and creating a reduced one unconditionally
// would shadow it for every later package. So create only when absent, and
// drop only what this test created.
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
			default_code VARCHAR(255),
			description_sale TEXT
		)`); err != nil {
		t.Fatalf("create product_product: %v", err)
	}
	return func() {
		_, _ = pool.Exec(context.Background(), `DROP TABLE IF EXISTS product_product CASCADE`)
	}
}

func TestSalesOrderLineComputation(t *testing.T) {
	// Not parallel: createTables drops and recreates sale_order and
	// sale_order_line, which races with any other test doing the same.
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

// TestSaleOrderLineNameDefaultsFromProduct covers APP-SALE-001: a line created
// with only order_id/product_id/qty/price_unit must succeed and carry the
// product's display name, as the reference's _compute_name does. Before the
// create-defaults hook this failed with SQLSTATE 23502 because
// sale_order_line.name is NOT NULL.
func TestSaleOrderLineNameDefaultsFromProduct(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	createTables(t, pool)
	dropProductTable := ensureProductTable(t, pool)
	t.Cleanup(dropProductTable)

	ctx := context.Background()
	reg := registry.GetRegistry()
	recomputeMgr := computed.NewRecomputeManager(pool)
	ctx = env.WithEnv(ctx, env.New(ctx, pool, 1))

	var productID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO product_product (name, default_code) VALUES ($1, $2) RETURNING id`,
		"ZQ7Name-Product", "ZQ7NAME").Scan(&productID); err != nil {
		t.Fatalf("seed product: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM product_product WHERE id = $1`, productID)
	})

	orderID, err := operations.Create(ctx, pool, reg, recomputeMgr, nil, "sale.order", "sale_order",
		map[string]interface{}{"name": "SO-NAME-1"})
	if err != nil {
		t.Fatalf("create sale order: %v", err)
	}

	// The exact shape from the task: no name supplied.
	lineID, err := operations.Create(ctx, pool, reg, recomputeMgr, nil, "sale.order.line", "sale_order_line",
		map[string]interface{}{
			"order_id":        orderID,
			"product_id":      productID,
			"product_uom_qty": 1.0,
			"price_unit":      5.0,
		})
	if err != nil {
		t.Fatalf("create sale order line without a name: %v", err)
	}

	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM sale_order_line WHERE id = $1`, lineID).Scan(&name); err != nil {
		t.Fatalf("read line name: %v", err)
	}
	if want := "[ZQ7NAME] ZQ7Name-Product"; name != want {
		t.Errorf("default line name = %q, want %q", name, want)
	}

	// A product with description_sale: the reference's _compute_name appends it
	// after a newline, so the line name is "display_name\ndescription_sale".
	var describedProductID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO product_product (name, default_code, description_sale) VALUES ($1, $2, $3) RETURNING id`,
		"ZQ7Desc-Product", "ZQ7DESC", "Sales copy for the customer").Scan(&describedProductID); err != nil {
		t.Fatalf("seed product with description_sale: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM product_product WHERE id = $1`, describedProductID)
	})

	describedLineID, err := operations.Create(ctx, pool, reg, recomputeMgr, nil, "sale.order.line", "sale_order_line",
		map[string]interface{}{
			"order_id":        orderID,
			"product_id":      describedProductID,
			"product_uom_qty": 1.0,
			"price_unit":      5.0,
		})
	if err != nil {
		t.Fatalf("create sale order line for a described product: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT name FROM sale_order_line WHERE id = $1`, describedLineID).Scan(&name); err != nil {
		t.Fatalf("read described line name: %v", err)
	}
	if want := "[ZQ7DESC] ZQ7Desc-Product\nSales copy for the customer"; name != want {
		t.Errorf("described line name = %q, want %q", name, want)
	}

	// A name the caller provides is their data and must not be overwritten.
	explicitID, err := operations.Create(ctx, pool, reg, recomputeMgr, nil, "sale.order.line", "sale_order_line",
		map[string]interface{}{
			"order_id":   orderID,
			"product_id": productID,
			"name":       "Custom line description",
		})
	if err != nil {
		t.Fatalf("create sale order line with an explicit name: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT name FROM sale_order_line WHERE id = $1`, explicitID).Scan(&name); err != nil {
		t.Fatalf("read explicit line name: %v", err)
	}
	if name != "Custom line description" {
		t.Errorf("explicit line name = %q, want %q", name, "Custom line description")
	}
}

// TestProductDisplayName pins the sale-line name mirror of the product.product
// display_name compute: a product with neither name nor default_code yields the
// empty string, not a placeholder, matching the reference.
func TestProductDisplayName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		label       string
		name        string
		defaultCode string
		want        string
	}{
		{"name and code", "Widget", "WDG", "[WDG] Widget"},
		{"name only", "Widget", "", "Widget"},
		{"code only", "", "WDG", "[WDG]"},
		{"neither name nor code", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			if got := productDisplayName(tt.name, tt.defaultCode); got != tt.want {
				t.Errorf("productDisplayName(%q, %q) = %q, want %q", tt.name, tt.defaultCode, got, tt.want)
			}
		})
	}
}

// TestQtyDeliveredIsStored covers APP-SALE-001: sale_stock stores
// sale.order.line.qty_delivered, so a domain can filter, group and sort on it.
// A computed field is not searchable, so the registry must declare it stored
// with no compute method.
func TestQtyDeliveredIsStored(t *testing.T) {
	lineModel, ok := registry.GetRegistry().Get("sale.order.line")
	if !ok {
		t.Fatal("sale.order.line is not registered")
	}
	field, ok := lineModel.Fields()["qty_delivered"]
	if !ok {
		t.Fatal("sale.order.line.qty_delivered is not registered")
	}
	if !field.Store() {
		t.Error("qty_delivered is not stored; a domain cannot filter on it")
	}
	if field.Compute() != "" {
		t.Errorf("qty_delivered has compute %q; a computed read is not searchable", field.Compute())
	}
}

// TestSaleOrderStateSelection pins sale.order.state to the pinned reference's
// own fields_get options and proves it now rejects a value outside that list
// while accepting every declared one.
func TestSaleOrderStateSelection(t *testing.T) {
	testutil.AssertSelectionValues(t, "sale.order", "state", []testutil.SelectionOption{
		{Value: "draft", Label: "Quotation"},
		{Value: "sent", Label: "Quotation Sent"},
		{Value: "sale", Label: "Sales Order"},
		{Value: "cancel", Label: "Cancelled"},
	})
}
