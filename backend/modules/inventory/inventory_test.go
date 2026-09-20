package inventory_test

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"

	// Import the inventory package to ensure its init() registers models.
	_ "github.com/buya-v/godo/modules/inventory"
)

func TestInventoryModelsRegistration(t *testing.T) {
	reg := registry.GetRegistry()

	cases := []struct {
		model string
		table string
	}{
		{"stock.location", "stock_location"},
		{"stock.warehouse", "stock_warehouse"},
		{"stock.move", "stock_move"},
		{"stock.quant", "stock_quant"},
	}

	for _, tc := range cases {
		model, ok := reg.Get(tc.model)
		if !ok {
			t.Errorf("model %q was not found in the registry", tc.model)
			continue
		}
		if model.Table() != tc.table {
			t.Errorf("model %q has table %q, want %q", tc.model, model.Table(), tc.table)
		}
	}
}

func TestInventoryRequiredFields(t *testing.T) {
	reg := registry.GetRegistry()

	// stock.warehouse requires name and code for the create flow.
	warehouse, ok := reg.Get("stock.warehouse")
	if !ok {
		t.Fatal("stock.warehouse not registered")
	}
	for _, field := range []string{"name", "code"} {
		f, ok := warehouse.Fields()[field]
		if !ok {
			t.Errorf("stock.warehouse missing field %q", field)
			continue
		}
		if !f.Required() {
			t.Errorf("stock.warehouse field %q should be required", field)
		}
	}

	// stock.quant requires product_id and location_id, mirroring Odoo's
	// on-hand inventory key.
	quant, ok := reg.Get("stock.quant")
	if !ok {
		t.Fatal("stock.quant not registered")
	}
	for _, field := range []string{"product_id", "location_id"} {
		f, ok := quant.Fields()[field]
		if !ok {
			t.Errorf("stock.quant missing field %q", field)
			continue
		}
		if !f.Required() {
			t.Errorf("stock.quant field %q should be required", field)
		}
		if f.Type() != "many2one" {
			t.Errorf("stock.quant field %q should be many2one, got %q", field, f.Type())
		}
	}
}

// TestAnnotatedSelectionFields pins the shared inventory selection fields to
// the pinned reference's own fields_get options and proves each now rejects a
// value outside that list, while still accepting every value inside it.
func TestAnnotatedSelectionFields(t *testing.T) {
	testutil.AssertSelectionValues(t, "stock.location", "usage", []testutil.SelectionOption{
		{Value: "supplier", Label: "Vendor Location"},
		{Value: "view", Label: "View"},
		{Value: "internal", Label: "Internal Location"},
		{Value: "customer", Label: "Customer Location"},
		{Value: "inventory", Label: "Inventory Loss"},
		{Value: "production", Label: "Production"},
		{Value: "transit", Label: "Transit Location"},
	})
	testutil.AssertSelectionValues(t, "stock.move", "state", []testutil.SelectionOption{
		{Value: "draft", Label: "New"},
		{Value: "waiting", Label: "Waiting Another Move"},
		{Value: "confirmed", Label: "Waiting Availability"},
		{Value: "partially_available", Label: "Partially Available"},
		{Value: "assigned", Label: "Available"},
		{Value: "done", Label: "Done"},
		{Value: "cancel", Label: "Cancelled"},
	})
}
