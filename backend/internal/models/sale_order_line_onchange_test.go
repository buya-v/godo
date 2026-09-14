package models

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestSaleLineRefID covers the many2one value shapes an RPC onchange can
// deliver for product_id.
func TestSaleLineRefID(t *testing.T) {
	cases := []struct {
		name string
		in   interface{}
		want int64
		ok   bool
	}{
		{"int", 7, 7, true},
		{"int32", int32(8), 8, true},
		{"int64", int64(9), 9, true},
		{"float64 integral", float64(10), 10, true},
		{"float64 fractional", float64(10.5), 10, false},
		{"json number", json.Number("11"), 11, true},
		{"recordset pair", []interface{}{float64(12), "Product"}, 12, true},
		{"empty pair", []interface{}{}, 0, false},
		{"nil", nil, 0, false},
		{"string", "13", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := saleLineRefID(tc.in)
			if got != tc.want || ok != tc.ok {
				t.Errorf("saleLineRefID(%#v) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
			}
		})
	}
}

// TestSaleOrderLineProductOnchangeIgnoresOtherChanges pins that the hook only
// reacts to a product_id change and never queries the database otherwise.
func TestSaleOrderLineProductOnchangeIgnoresOtherChanges(t *testing.T) {
	ctx := context.Background()
	if got := saleOrderLineProductOnchange(ctx, nil, map[string]interface{}{"product_id": 1}, []string{"name"}); got != nil {
		t.Errorf("non-product change returned %v, want nil", got)
	}
	if got := saleOrderLineProductOnchange(ctx, nil, map[string]interface{}{}, []string{"product_id"}); got != nil {
		t.Errorf("missing product_id returned %v, want nil", got)
	}
}

// TestSaleOrderLineProductOnchangeFillsFromProduct exercises the WEB-002 hook
// against a real product row: name carries the display label plus
// description_sale on a new line, product_uom carries the product's uom_id and
// price_unit carries its list_price.
func TestSaleOrderLineProductOnchangeFillsFromProduct(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	// The shared test database has no product tables (the product module is
	// not installed there), so build the one table the hook reads in a
	// throwaway schema inside a transaction that is rolled back.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("solonchange_%d", time.Now().UnixNano())
	for _, statement := range []string{
		`CREATE SCHEMA ` + schema,
		`SET LOCAL search_path TO ` + schema,
		`CREATE TABLE product_product (
			id bigserial PRIMARY KEY,
			name text NOT NULL,
			default_code text,
			description_sale text,
			list_price numeric(15, 4),
			uom_id bigint,
			type text
		)`,
	} {
		if _, err := txPool.Exec(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	const uomID = 7
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	insertProduct := func(name, code, description string) int {
		t.Helper()
		var descriptionArg interface{}
		if description != "" {
			descriptionArg = description
		}
		var id int
		if err := txPool.QueryRow(ctx,
			`INSERT INTO product_product (name, default_code, description_sale, list_price, uom_id, type)
			 VALUES ($1, $2, $3, $4, $5, 'service') RETURNING id`,
			name, code, descriptionArg, 42.5, uomID).Scan(&id); err != nil {
			t.Fatalf("insert product %q: %v", name, err)
		}
		return id
	}

	cases := []struct {
		label       string
		code        string
		description string
		wantName    string
	}{
		{"with description_sale", "ZQ7SOL" + suffix, "Sale desc line", "[ZQ7SOL" + suffix + "] Test Product " + suffix + "\nSale desc line"},
		{"without description_sale", "", "", "Test Product " + suffix},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			productID := insertProduct("Test Product "+suffix, tc.code, tc.description)
			effects := saleOrderLineProductOnchange(ctx, txPool,
				map[string]interface{}{"product_id": productID}, []string{"product_id"})
			if got, _ := effects["name"].(string); got != tc.wantName {
				t.Errorf("name = %q, want %q", got, tc.wantName)
			}
			if got, ok := effects["price_unit"].(float64); !ok || got != 42.5 {
				t.Errorf("price_unit = %v, want 42.5", effects["price_unit"])
			}
			if got, ok := effects["product_uom"].(int64); !ok || got != int64(uomID) {
				t.Errorf("product_uom = %v, want %d", effects["product_uom"], uomID)
			}
		})
	}
}
