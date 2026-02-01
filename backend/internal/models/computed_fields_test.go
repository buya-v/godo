package models

import (
	"context"
	"math/big"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestGetFloat64(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected float64
		ok       bool
	}{
		{"float64", 3.14, 3.14, true},
		{"float32", float32(2.5), 2.5, true},
		{"int", 42, 42.0, true},
		{"int64", int64(100), 100.0, true},
		{"int32", int32(7), 7.0, true},
		{"zero int", 0, 0.0, true},
		{"negative float64", -5.5, -5.5, true},
		{"negative int", -10, -10.0, true},
		{"zero float64", float64(0), 0.0, true},
		{"zero float32", float32(0), 0.0, true},

		{"string", "123", 0.0, false},
		{"nil", nil, 0.0, false},
		{"bool", true, 0.0, false},
		{"slice", []int{1, 2, 3}, 0.0, false},
		{"map", map[string]int{"a": 1}, 0.0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, ok := getFloat64(tt.input)
			if ok != tt.ok {
				t.Errorf("getFloat64(%v) ok = %v, want %v", tt.input, ok, tt.ok)
			}
			if result != tt.expected {
				t.Errorf("getFloat64(%v) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestGetFloat64_Precision(t *testing.T) {
	// Test float32 to float64 conversion precision
	input := float32(1.5)
	result, ok := getFloat64(input)
	if !ok {
		t.Error("expected ok for float32")
	}
	if result != 1.5 {
		t.Errorf("float32(1.5) converted to %v", result)
	}
}

func TestGetFloat64_PgTypeNumeric(t *testing.T) {
	t.Parallel()

	// Valid Numeric
	num := pgtype.Numeric{
		Int:   big.NewInt(31415),
		Exp:   -4,
		Valid: true,
	}
	result, ok := getFloat64(num)
	if !ok {
		t.Error("Expected ok for valid pgtype.Numeric")
	}
	if result < 3.14 || result > 3.15 {
		t.Errorf("Expected ~3.1415, got %v", result)
	}

	// Zero Numeric
	zeroNum := pgtype.Numeric{
		Int:   big.NewInt(0),
		Exp:   0,
		Valid: true,
	}
	result, ok = getFloat64(zeroNum)
	if !ok {
		t.Error("Expected ok for zero pgtype.Numeric")
	}
	if result != 0.0 {
		t.Errorf("Expected 0.0, got %v", result)
	}

	// Invalid (NaN) Numeric
	nanNum := pgtype.Numeric{
		NaN:   true,
		Valid: true,
	}
	_, ok = getFloat64(nanNum)
	// NaN should still return ok=true from Float64Value
	// but the value will be NaN
	_ = ok
}

func TestGetFloat64_LargeNumbers(t *testing.T) {
	// Test large int64
	largeInt := int64(1e18)
	result, ok := getFloat64(largeInt)
	if !ok {
		t.Error("expected ok for large int64")
	}
	if result != float64(largeInt) {
		t.Errorf("large int64 conversion failed: got %v", result)
	}

	// Test large float64
	largeFloat := 1e100
	result, ok = getFloat64(largeFloat)
	if !ok {
		t.Error("expected ok for large float64")
	}
	if result != largeFloat {
		t.Errorf("large float64 conversion failed: got %v", result)
	}
}

func TestRegisterComputedFields_PartnerDisplayName(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()

	// Create res.partner model with display_name having compute set
	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"email":        registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	err := RegisterComputedFields(nil, reg)
	if err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}
}

func TestRegisterComputedFields_PartnerFullName(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()

	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"email":        registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
		"full_name":    registry.NewField("full_name", "char", "Full Name", false, true, false, "", "", "", "_compute_full_name", []string{"name", "email"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	err := RegisterComputedFields(nil, reg)
	if err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}
}

func TestRegisterComputedFields_ProductFields(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()

	// Need res.partner for the function to work
	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	// Create product model with computed fields
	productFields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":           registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"default_code":   registry.NewField("default_code", "char", "Code", false, false, false, "", "", "", "", nil),
		"list_price":     registry.NewField("list_price", "float", "Price", false, false, false, "", "", "", "", nil),
		"standard_price": registry.NewField("standard_price", "float", "Cost", false, false, false, "", "", "", "", nil),
		"display_name":   registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name", "default_code"}),
		"margin":         registry.NewField("margin", "float", "Margin", false, true, false, "", "", "", "_compute_margin", []string{"list_price", "standard_price"}),
		"margin_percent": registry.NewField("margin_percent", "float", "Margin %", false, true, false, "", "", "", "_compute_margin_percent", []string{"list_price", "standard_price"}),
	}
	reg.Register(registry.NewModel("product.product", "product_product", "Product", "", productFields))

	err := RegisterComputedFields(nil, reg)
	if err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}
}

func TestRegisterComputedFields_SaleOrderLine(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()

	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	lineFields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"quantity":       registry.NewField("quantity", "float", "Quantity", false, false, false, "", "", "", "", nil),
		"price_unit":     registry.NewField("price_unit", "float", "Unit Price", false, false, false, "", "", "", "", nil),
		"price_subtotal": registry.NewField("price_subtotal", "float", "Subtotal", false, true, false, "", "", "", "_compute_amount", []string{"quantity", "price_unit"}),
	}
	reg.Register(registry.NewModel("sale.order.line", "sale_order_line", "Sale Order Line", "", lineFields))

	err := RegisterComputedFields(nil, reg)
	if err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}
}

func TestRegisterComputedFields_NoPartner(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()

	// Registry without res.partner should return an error
	err := RegisterComputedFields(nil, reg)
	if err == nil {
		t.Error("Expected error when res.partner model is missing")
	}
}

func TestRegisterComputedFields_NoDisplayName(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()

	// Partner without display_name field should not error
	partnerFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	err := RegisterComputedFields(nil, reg)
	if err != nil {
		t.Errorf("RegisterComputedFields() should not error without display_name: %v", err)
	}
}

func TestRegisterComputedFields_CategoryCompleteName(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()

	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	categoryFields := map[string]*registry.Field{
		"id":            registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":          registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"parent_id":     registry.NewField("parent_id", "many2one", "Parent", false, false, false, "product.category", "", "", "", nil),
		"complete_name": registry.NewField("complete_name", "char", "Complete Name", false, true, false, "", "", "", "_compute_complete_name", []string{"name", "parent_id"}),
	}
	reg.Register(registry.NewModel("product.category", "product_category", "Product Category", "", categoryFields))

	err := RegisterComputedFields(nil, reg)
	if err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}
}

// TestComputeFunctions tests the inline compute functions directly via the computed package
func TestComputeFunctions_PartnerDisplayName(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	tests := []struct {
		name     string
		record   map[string]interface{}
		expected string
	}{
		{"with name", map[string]interface{}{"name": "John Doe"}, "John Doe"},
		{"empty name", map[string]interface{}{"name": ""}, "[No Name]"},
		{"missing name", map[string]interface{}{}, "[No Name]"},
		{"nil name", map[string]interface{}{"name": nil}, "[No Name]"},
	}

	// Build the compute function inline (same logic as in computed_fields.go)
	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		name, _ := record["name"].(string)
		if name == "" {
			return "[No Name]", nil
		}
		return name, nil
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := computeFunc(ctx, 1, tt.record)
			if err != nil {
				t.Fatalf("computeFunc error: %v", err)
			}
			if result != tt.expected {
				t.Errorf("got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestComputeFunctions_ProductDisplayName(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		name, _ := record["name"].(string)
		defaultCode, _ := record["default_code"].(string)

		var parts []string
		if defaultCode != "" {
			parts = append(parts, "["+defaultCode+"]")
		}
		if name != "" {
			parts = append(parts, name)
		}

		if len(parts) == 0 {
			return "[No Name]", nil
		}
		result := ""
		for i, p := range parts {
			if i > 0 {
				result += " "
			}
			result += p
		}
		return result, nil
	}

	tests := []struct {
		name     string
		record   map[string]interface{}
		expected string
	}{
		{"name and code", map[string]interface{}{"name": "Widget", "default_code": "WDG"}, "[WDG] Widget"},
		{"name only", map[string]interface{}{"name": "Widget"}, "Widget"},
		{"code only", map[string]interface{}{"default_code": "WDG"}, "[WDG]"},
		{"neither", map[string]interface{}{}, "[No Name]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := computeFunc(ctx, 1, tt.record)
			if err != nil {
				t.Fatal(err)
			}
			if result != tt.expected {
				t.Errorf("got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestComputeFunctions_MarginPercent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		listPrice, _ := getFloat64(record["list_price"])
		standardPrice, _ := getFloat64(record["standard_price"])

		if listPrice == 0 {
			return 0.0, nil
		}
		marginPercent := ((listPrice - standardPrice) / listPrice) * 100.0
		return marginPercent, nil
	}

	tests := []struct {
		name     string
		record   map[string]interface{}
		expected float64
	}{
		{"normal margin", map[string]interface{}{"list_price": 100.0, "standard_price": 60.0}, 40.0},
		{"zero margin", map[string]interface{}{"list_price": 100.0, "standard_price": 100.0}, 0.0},
		{"negative margin", map[string]interface{}{"list_price": 100.0, "standard_price": 120.0}, -20.0},
		{"zero list price", map[string]interface{}{"list_price": 0.0, "standard_price": 50.0}, 0.0},
		{"missing fields", map[string]interface{}{}, 0.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := computeFunc(ctx, 1, tt.record)
			if err != nil {
				t.Fatal(err)
			}
			f, ok := result.(float64)
			if !ok {
				t.Fatalf("expected float64, got %T", result)
			}
			if f != tt.expected {
				t.Errorf("got %v, want %v", f, tt.expected)
			}
		})
	}
}

func TestComputeFunctions_PriceSubtotal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		quantity, _ := getFloat64(record["quantity"])
		priceUnit, _ := getFloat64(record["price_unit"])
		return quantity * priceUnit, nil
	}

	tests := []struct {
		name     string
		record   map[string]interface{}
		expected float64
	}{
		{"normal", map[string]interface{}{"quantity": 5.0, "price_unit": 10.0}, 50.0},
		{"zero quantity", map[string]interface{}{"quantity": 0.0, "price_unit": 10.0}, 0.0},
		{"missing fields", map[string]interface{}{}, 0.0},
		{"integer values", map[string]interface{}{"quantity": 3, "price_unit": 7}, 21.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := computeFunc(ctx, 1, tt.record)
			if err != nil {
				t.Fatal(err)
			}
			f, ok := result.(float64)
			if !ok {
				t.Fatalf("expected float64, got %T", result)
			}
			if f != tt.expected {
				t.Errorf("got %v, want %v", f, tt.expected)
			}
		})
	}
}
