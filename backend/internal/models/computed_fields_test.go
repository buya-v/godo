package models

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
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

// TestSaleOrderLineAmountsHonourDiscount exercises the compute functions the
// live server registers for sale.order.line. The reference _compute_amount
// yields qty * price_unit * (1 - discount/100); price_tax is 0 because godo has
// no tax model, and price_total is price_subtotal + price_tax. Reference
// values (Odoo 18, pinned godo_ref_apps): qty 2, price 100, discount 10 gives
// price_subtotal 180.0, price_tax 0.0, price_total 180.0.
func TestSaleOrderLineAmountsHonourDiscount(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()

	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	lineFields := map[string]*registry.Field{
		"id":              registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"product_uom_qty": registry.NewField("product_uom_qty", "float", "Quantity", false, false, false, "", "", "", "", nil),
		"price_unit":      registry.NewField("price_unit", "float", "Unit Price", false, false, false, "", "", "", "", nil),
		"discount":        registry.NewField("discount", "float", "Discount (%)", false, false, false, "", "", "", "", nil),
		"price_subtotal":  registry.NewField("price_subtotal", "float", "Subtotal", false, true, false, "", "", "", "_compute_amount", []string{"product_uom_qty", "price_unit", "discount"}),
		"price_tax":       registry.NewField("price_tax", "float", "Total Tax", false, true, false, "", "", "", "_compute_amount", []string{}),
		"price_total":     registry.NewField("price_total", "float", "Total", false, true, false, "", "", "", "_compute_amount", []string{"price_subtotal", "price_tax"}),
	}
	reg.Register(registry.NewModel("sale.order.line", "sale_order_line", "Sale Order Line", "", lineFields))

	if err := RegisterComputedFields(nil, reg); err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}

	methods := computed.GetMethodRegistry()
	subtotalFn, ok := methods.Get("sale.order.line", "price_subtotal")
	if !ok {
		t.Fatal("sale.order.line price_subtotal compute not registered")
	}
	taxFn, ok := methods.Get("sale.order.line", "price_tax")
	if !ok {
		t.Fatal("sale.order.line price_tax compute not registered")
	}
	totalFn, ok := methods.Get("sale.order.line", "price_total")
	if !ok {
		t.Fatal("sale.order.line price_total compute not registered")
	}

	ctx := context.Background()
	record := map[string]interface{}{
		"product_uom_qty": float64(2),
		"price_unit":      float64(100),
		"discount":        float64(10),
	}
	subtotal, err := subtotalFn(ctx, 1, record)
	if err != nil {
		t.Fatalf("price_subtotal compute error = %v", err)
	}
	if got := subtotal.(float64); got != 180 {
		t.Errorf("price_subtotal = %v, want 180 (discount ignored?)", got)
	}

	tax, err := taxFn(ctx, 1, record)
	if err != nil {
		t.Fatalf("price_tax compute error = %v", err)
	}
	if got := tax.(float64); got != 0 {
		t.Errorf("price_tax = %v, want 0 (no tax model in godo)", got)
	}

	// price_total reads the stored values back, as recompute does.
	record["price_subtotal"] = subtotal
	record["price_tax"] = tax
	total, err := totalFn(ctx, 1, record)
	if err != nil {
		t.Fatalf("price_total compute error = %v", err)
	}
	if got := total.(float64); got != 180 {
		t.Errorf("price_total = %v, want 180 (subtotal + 0 tax)", got)
	}

	// No discount keeps the plain qty * price result.
	noDiscount := map[string]interface{}{
		"product_uom_qty": float64(2),
		"price_unit":      float64(10),
		"discount":        float64(0),
	}
	subtotal, err = subtotalFn(ctx, 2, noDiscount)
	if err != nil {
		t.Fatalf("price_subtotal compute error = %v", err)
	}
	if got := subtotal.(float64); got != 20 {
		t.Errorf("price_subtotal without discount = %v, want 20", got)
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

// TestComputeFunctions_PartnerDisplayName pins res.partner._get_complete_name's
// formatting: a parentless partner is (name or "").strip() -- so a nameless
// partner reports "" and no placeholder such as "[No Name]" (matching the
// pinned Odoo 18 reference, which creates name_create("   ") as a partner named
// ""). A contact under a company is "<company>, <name>" stripped, which is why
// a nameless contact of a company is "Acme,". A nameless partner of a displayed
// address type is named after that type before the prefix is applied, e.g.
// "Acme, Invoice Address"; a contact stays nameless ("Acme,"). The
// prefix/hasPrefix arguments stand in for the value partnerParentPrefix
// resolves from the database; the live resolution is covered by
// TestPartnerParentPrefixIntegration.
func TestComputeFunctions_PartnerDisplayName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		record    map[string]interface{}
		prefix    string
		hasPrefix bool
		expected  string
	}{
		{"with name", map[string]interface{}{"name": "John Doe"}, "", false, "John Doe"},
		{"trims surrounding space", map[string]interface{}{"name": "  John Doe  "}, "", false, "John Doe"},
		{"empty name", map[string]interface{}{"name": ""}, "", false, ""},
		{"whitespace only name", map[string]interface{}{"name": "   "}, "", false, ""},
		{"missing name", map[string]interface{}{}, "", false, ""},
		{"nil name", map[string]interface{}{"name": nil}, "", false, ""},
		{"child of a company", map[string]interface{}{"name": "John"}, "Acme", true, "Acme, John"},
		{"nameless child of a company", map[string]interface{}{"name": ""}, "Acme", true, "Acme,"},
		{"nameless contact child of a company", map[string]interface{}{"name": "", "type": "contact"}, "Acme", true, "Acme,"},
		{"nameless invoice child of a company", map[string]interface{}{"name": "", "type": "invoice"}, "Acme", true, "Acme, Invoice Address"},
		{"nameless delivery child of a company", map[string]interface{}{"name": "", "type": "delivery"}, "Acme", true, "Acme, Delivery Address"},
		{"nameless other child of a company", map[string]interface{}{"name": "", "type": "other"}, "Acme", true, "Acme, Other Address"},
		{"named other child keeps its name", map[string]interface{}{"name": "Dock", "type": "other"}, "Acme", true, "Acme, Dock"},
		{"type label needs the guard", map[string]interface{}{"name": "", "type": "invoice"}, "", false, ""},
		{"company gets the type label but no prefix", map[string]interface{}{"name": "", "type": "invoice", "is_company": true}, "", true, "Invoice Address"},
		{"child keeps name whitespace", map[string]interface{}{"name": "  John  "}, "Acme", true, "Acme,   John"},
		{"parent that is not a company", map[string]interface{}{"name": "Kid"}, "Contact", true, "Contact, Kid"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := partnerDisplayName(tt.record, tt.prefix, tt.hasPrefix); got != tt.expected {
				t.Errorf("partnerDisplayName() = %q, want %q", got, tt.expected)
			}
		})
	}
}

// TestPartnerParentPrefixIntegration walks the real res_partner parent chain
// that partnerParentPrefix resolves, mirroring a live probe of the pinned Odoo
// 18 reference (name / display_name read back for each fixture):
//
//	Acme(company) -> John              "Acme, John"
//	Acme(company) -> ""                "Acme,"
//	Acme(company) -> "" (invoice)      "Acme, Invoice Address"
//	Contact(contact) -> Kid            "Contact, Kid"
//	Holding(company) -> Mid(contact) -> Kid2  "Holding, Kid2"
//	"" (company_name=Acme Ltd)         "Acme Ltd,"
//
// A company and a parentless contact get no prefix, a dangling parent_id falls
// back to the bare name, and company_name supplies the prefix when the chain
// has no company ancestor.
func TestPartnerParentPrefixIntegration(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	prefix := fmt.Sprintf("ORM007Probe-%d", time.Now().UnixNano())
	insert := func(name string, isCompany bool, parentID int) int {
		t.Helper()
		var parent interface{}
		if parentID > 0 {
			parent = parentID
		}
		var id int
		err := pool.QueryRow(ctx,
			`INSERT INTO res_partner (name, is_company, parent_id, active) VALUES ($1, $2, $3, true) RETURNING id`,
			name, isCompany, parent).Scan(&id)
		if err != nil {
			t.Fatalf("insert partner %q: %v", name, err)
		}
		return id
	}

	acme := insert(prefix+"-Acme", true, 0)
	john := insert(prefix+"-John", false, acme)
	noname := insert("", false, acme)
	contact := insert(prefix+"-Contact", false, 0)
	kid := insert(prefix+"-Kid", false, contact)
	holding := insert(prefix+"-Holding", true, 0)
	mid := insert(prefix+"-Mid", false, holding)
	kid2 := insert(prefix+"-Kid2", false, mid)

	inserted := []int{acme, john, noname, contact, kid, holding, mid, kid2}
	t.Cleanup(func() {
		for i := len(inserted) - 1; i >= 0; i-- {
			if _, err := pool.Exec(ctx, `DELETE FROM res_partner WHERE id = $1`, inserted[i]); err != nil {
				t.Errorf("cleanup partner %d: %v", inserted[i], err)
			}
		}
	})

	cases := []struct {
		label       string
		name        string
		isCompany   bool
		parentID    int
		companyName string
		addressType string
		want        string
	}{
		{"company has no prefix", prefix + "-Acme", true, 0, "", "", prefix + "-Acme"},
		{"named child of a company", prefix + "-John", false, acme, "", "", prefix + "-Acme, " + prefix + "-John"},
		{"nameless child of a company", "", false, acme, "", "", prefix + "-Acme,"},
		{"nameless invoice child names itself", "", false, acme, "", "invoice", prefix + "-Acme, Invoice Address"},
		{"nameless delivery child names itself", "", false, acme, "", "delivery", prefix + "-Acme, Delivery Address"},
		{"nameless other child names itself", "", false, acme, "", "other", prefix + "-Acme, Other Address"},
		{"nameless contact child stays nameless", "", false, acme, "", "contact", prefix + "-Acme,"},
		{"parentless contact has no prefix", prefix + "-Contact", false, 0, "", "", prefix + "-Contact"},
		{"child of a contact uses the contact name", prefix + "-Kid", false, contact, "", "", prefix + "-Contact, " + prefix + "-Kid"},
		{"contact child of a company", prefix + "-Mid", false, holding, "", "", prefix + "-Holding, " + prefix + "-Mid"},
		{"grandchild uses the nearest company ancestor", prefix + "-Kid2", false, mid, "", "", prefix + "-Holding, " + prefix + "-Kid2"},
		{"company_name prefixes a parentless partner", "", false, 0, "Acme Ltd", "", "Acme Ltd,"},
		{"company_name is used when the chain has no company", "", false, contact, "Acme Ltd", "", "Acme Ltd,"},
		{"company ancestor wins over company_name", prefix + "-Kid", false, acme, "Acme Ltd", "", prefix + "-Acme, " + prefix + "-Kid"},
		{"missing parent falls back to the bare name", prefix + "-Orphan", false, 2147480000, "", "", prefix + "-Orphan"},
	}

	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			record := map[string]interface{}{"name": tc.name, "is_company": tc.isCompany}
			if tc.parentID > 0 {
				record["parent_id"] = tc.parentID
			}
			if tc.companyName != "" {
				record["company_name"] = tc.companyName
			}
			if tc.addressType != "" {
				record["type"] = tc.addressType
			}
			resolved, hasPrefix := partnerParentPrefix(ctx, pool, record)
			if got := partnerDisplayName(record, resolved, hasPrefix); got != tc.want {
				t.Errorf("display_name = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestComputeFunctions_ProductDisplayName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		record   map[string]interface{}
		expected string
	}{
		{"name and code", map[string]interface{}{"name": "Widget", "default_code": "WDG"}, "[WDG] Widget"},
		{"name only", map[string]interface{}{"name": "Widget"}, "Widget"},
		{"code only", map[string]interface{}{"default_code": "WDG"}, "[WDG]"},
		{"empty name", map[string]interface{}{"name": ""}, ""},
		{"neither", map[string]interface{}{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := productDisplayName(tt.record); got != tt.expected {
				t.Errorf("productDisplayName() = %q, want %q", got, tt.expected)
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

// TestRegisterComputedFields_RelatedFieldDependencies tests that RegisterComputedFields
// correctly tracks related field dependencies (e.g., partner_id.country_id) in the dependency graph.
func TestRegisterComputedFields_RelatedFieldDependencies(t *testing.T) {
	graph := computed.GetGraph()
	graph.Clear()
	defer graph.Clear()

	reg := registry.NewRegistry()

	// Base models: res.partner
	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"email":        registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"country_id":   registry.NewField("country_id", "many2one", "Country", false, false, false, "res.country", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	// Model with related field dependencies: sale.order
	orderFields := map[string]*registry.Field{
		"id":                 registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":               registry.NewField("name", "char", "Order Reference", true, false, false, "", "", "", "", nil),
		"partner_id":         registry.NewField("partner_id", "many2one", "Customer", true, false, false, "res.partner", "", "", "", nil),
		"partner_country_id": registry.NewField("partner_country_id", "many2one", "Partner Country", false, true, false, "res.country", "", "", "_compute_partner_country", []string{"partner_id.country_id"}),
		"partner_name":       registry.NewField("partner_name", "char", "Partner Name", false, true, false, "", "", "", "_compute_partner_name", []string{"partner_id.name"}),
		"partner_email":      registry.NewField("partner_email", "char", "Partner Email", false, true, false, "", "", "", "_compute_partner_email", []string{"partner_id.email"}),
	}
	reg.Register(registry.NewModel("sale.order", "sale_order", "Sales Order", "", orderFields))

	err := RegisterComputedFields(nil, reg)
	if err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}

	// Verify dependencies registered in graph for sale.order.partner_country_id
	depsCountry := graph.GetDependencies("sale.order.partner_country_id")
	if len(depsCountry) != 1 || depsCountry[0] != "partner_id.country_id" {
		t.Errorf("expected dependencies [partner_id.country_id], got %v", depsCountry)
	}

	// Verify dependencies registered for sale.order.partner_name
	depsName := graph.GetDependencies("sale.order.partner_name")
	if len(depsName) != 1 || depsName[0] != "partner_id.name" {
		t.Errorf("expected dependencies [partner_id.name], got %v", depsName)
	}

	// Verify dependencies registered for sale.order.partner_email
	depsEmail := graph.GetDependencies("sale.order.partner_email")
	if len(depsEmail) != 1 || depsEmail[0] != "partner_id.email" {
		t.Errorf("expected dependencies [partner_id.email], got %v", depsEmail)
	}

	// Verify dependents lookup for related field partner_id.country_id
	dependentsCountry := graph.GetDependents("partner_id.country_id")
	if len(dependentsCountry) != 1 || dependentsCountry[0] != "sale.order.partner_country_id" {
		t.Errorf("expected dependents of partner_id.country_id to be [sale.order.partner_country_id], got %v", dependentsCountry)
	}

	// Verify dependents lookup for related field partner_id.name
	dependentsName := graph.GetDependents("partner_id.name")
	if len(dependentsName) != 1 || dependentsName[0] != "sale.order.partner_name" {
		t.Errorf("expected dependents of partner_id.name to be [sale.order.partner_name], got %v", dependentsName)
	}
}

// TestComputedFields_MultiLevelAndChainedDependencies tests chained cascading dependencies
// starting from a related field (partner_id.country_id).
func TestComputedFields_MultiLevelAndChainedDependencies(t *testing.T) {
	graph := computed.GetGraph()
	graph.Clear()
	defer graph.Clear()

	reg := registry.NewRegistry()

	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	// sale.order with multi-level dependencies:
	// partner_id.country_id -> partner_country_id -> tax_rate -> amount_tax -> amount_total
	orderFields := map[string]*registry.Field{
		"id":                 registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"partner_id":         registry.NewField("partner_id", "many2one", "Customer", true, false, false, "res.partner", "", "", "", nil),
		"amount_untaxed":     registry.NewField("amount_untaxed", "float", "Untaxed", false, false, false, "", "", "", "", nil),
		"partner_country_id": registry.NewField("partner_country_id", "char", "Partner Country", false, true, false, "", "", "", "_compute_country", []string{"partner_id.country_id"}),
		"tax_rate":           registry.NewField("tax_rate", "float", "Tax Rate", false, true, false, "", "", "", "_compute_tax_rate", []string{"sale.order.partner_country_id"}),
		"amount_tax":         registry.NewField("amount_tax", "float", "Tax Amount", false, true, false, "", "", "", "_compute_amount_tax", []string{"sale.order.tax_rate", "sale.order.amount_untaxed"}),
		"amount_total":       registry.NewField("amount_total", "float", "Total", false, true, false, "", "", "", "_compute_amount_total", []string{"sale.order.amount_tax", "sale.order.amount_untaxed"}),
	}
	reg.Register(registry.NewModel("sale.order", "sale_order", "Sales Order", "", orderFields))

	err := RegisterComputedFields(nil, reg)
	if err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}

	// GetAllDependents on partner_id.country_id should return the entire chain:
	// sale.order.partner_country_id, sale.order.tax_rate, sale.order.amount_tax, sale.order.amount_total
	allDeps := graph.GetAllDependents("partner_id.country_id")
	expectedFields := map[string]bool{
		"sale.order.partner_country_id": false,
		"sale.order.tax_rate":           false,
		"sale.order.amount_tax":         false,
		"sale.order.amount_total":       false,
	}

	for _, dep := range allDeps {
		if _, ok := expectedFields[dep]; ok {
			expectedFields[dep] = true
		}
	}

	for field, found := range expectedFields {
		if !found {
			t.Errorf("expected field %s in GetAllDependents(partner_id.country_id), all returned: %v", field, allDeps)
		}
	}

	// Validate dependencies should pass with no cycles
	if err := graph.ValidateDependencies(); err != nil {
		t.Errorf("expected no circular dependency, got %v", err)
	}
}

// TestComputedFields_RecomputeManager_RelatedFieldTrigger tests triggering recomputation
// based on related field changes.
func TestComputedFields_RecomputeManager_RelatedFieldTrigger(t *testing.T) {
	graph := computed.GetGraph()
	graph.Clear()
	defer graph.Clear()

	// Setup graph with related field dependencies
	graph.AddDependency("sale.order.partner_country_id", []string{"sale.order.partner_id.country_id", "partner_id.country_id"})
	graph.AddDependency("sale.order.customer_address", []string{"partner_id.street", "partner_id.city"})

	rm := computed.NewRecomputeManager(nil)

	// Trigger recomputation when partner_id.country_id changes on order records 42 and 43
	rm.MarkDependents("sale.order", "partner_id.country_id", []int64{42, 43})

	pending := rm.GetPending()
	orderCountryPending, ok := pending["sale.order.partner_country_id"]
	if !ok {
		t.Fatalf("expected sale.order.partner_country_id to be marked for recompute, got pending: %v", pending)
	}

	if !orderCountryPending[42] || !orderCountryPending[43] {
		t.Errorf("expected records 42 and 43 to be marked, got %v", orderCountryPending)
	}

	// Trigger recompute directly for customer address
	rm.MarkForRecompute("sale.order", "customer_address", []int64{42})
	pending = rm.GetPending()
	if !pending["sale.order.customer_address"][42] {
		t.Errorf("expected customer_address on record 42 to be marked")
	}

	// Test clearing specific pending field
	rm.ClearPending("sale.order", "partner_country_id")
	pending = rm.GetPending()
	if _, ok := pending["sale.order.partner_country_id"]; ok {
		t.Error("expected sale.order.partner_country_id to be cleared from pending")
	}

	// Customer address should still be pending
	if !pending["sale.order.customer_address"][42] {
		t.Error("expected customer_address on record 42 to remain pending after selective clear")
	}

	// Test clear all
	rm.ClearAllPending()
	if len(rm.GetPending()) != 0 {
		t.Errorf("expected 0 pending items after ClearAllPending, got %d", len(rm.GetPending()))
	}
}

// TestComputedFields_DirectRegistrationWithRelatedDependencies tests direct registration
// via computed.RegisterComputedField and helper functions.
func TestComputedFields_DirectRegistrationWithRelatedDependencies(t *testing.T) {
	graph := computed.GetGraph()
	graph.Clear()
	defer graph.Clear()

	orderFields := map[string]*registry.Field{
		"id":              registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"partner_id":      registry.NewField("partner_id", "many2one", "Partner", false, false, false, "res.partner", "", "", "", nil),
		"partner_country": registry.NewField("partner_country", "char", "Partner Country", false, true, false, "", "", "", "_compute_partner_country", []string{"partner_id.country_id"}),
	}
	orderModel := registry.NewModel("sale.order", "sale_order", "Sale Order", "", orderFields)

	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		country, _ := record["partner_country"].(string)
		if country == "" {
			return "Unknown Country", nil
		}
		return country, nil
	}

	err := computed.RegisterComputedField(orderModel, "partner_country", "_compute_partner_country", []string{"partner_id.country_id"}, computeFunc)
	if err != nil {
		t.Fatalf("RegisterComputedField error: %v", err)
	}

	// Check IsComputed
	if !computed.IsComputed(orderModel, "partner_country") {
		t.Error("expected partner_country to be identified as computed")
	}

	if computed.IsComputed(orderModel, "partner_id") {
		t.Error("partner_id should not be identified as computed")
	}

	// Check GetComputedFields
	computedFields := computed.GetComputedFields(orderModel)
	if len(computedFields) != 1 || computedFields[0] != "partner_country" {
		t.Errorf("expected [partner_country], got %v", computedFields)
	}

	// Check dependency graph
	deps := graph.GetDependencies("sale.order.partner_country")
	if len(deps) != 1 || deps[0] != "partner_id.country_id" {
		t.Errorf("expected [partner_id.country_id], got %v", deps)
	}
}

// TestComputedFields_RelatedFieldComputeLogic tests compute function logic for resolving
// related field data.
func TestComputedFields_RelatedFieldComputeLogic(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Compute function simulating resolution of related partner fields (partner_id.country_id and partner_id.name)
	computePartnerSummary := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		partnerName, _ := record["partner_name"].(string)
		partnerCountry, _ := record["partner_country"].(string)

		if partnerName == "" && partnerCountry == "" {
			return "[Unknown Partner]", nil
		}
		if partnerCountry == "" {
			return partnerName, nil
		}
		if partnerName == "" {
			return fmt.Sprintf("Partner in %s", partnerCountry), nil
		}
		return fmt.Sprintf("%s (%s)", partnerName, partnerCountry), nil
	}

	tests := []struct {
		name     string
		record   map[string]interface{}
		expected string
	}{
		{
			name:     "both partner name and country present",
			record:   map[string]interface{}{"partner_name": "Acme Corp", "partner_country": "US"},
			expected: "Acme Corp (US)",
		},
		{
			name:     "only partner name present",
			record:   map[string]interface{}{"partner_name": "Acme Corp", "partner_country": ""},
			expected: "Acme Corp",
		},
		{
			name:     "only country present",
			record:   map[string]interface{}{"partner_name": "", "partner_country": "France"},
			expected: "Partner in France",
		},
		{
			name:     "neither present",
			record:   map[string]interface{}{},
			expected: "[Unknown Partner]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			val, err := computePartnerSummary(ctx, 1, tt.record)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if val != tt.expected {
				t.Errorf("got %v, want %v", val, tt.expected)
			}
		})
	}
}

// TestComputedFields_CircularDependencyDetection tests circular dependency validation
// when related fields form loops.
func TestComputedFields_CircularDependencyDetection(t *testing.T) {
	graph := computed.GetGraph()
	graph.Clear()
	defer graph.Clear()

	// Add circular related field dependencies: A -> B -> A
	graph.AddDependency("sale.order.partner_country_id", []string{"res.partner.order_country"})
	graph.AddDependency("res.partner.order_country", []string{"sale.order.partner_country_id"})

	err := graph.ValidateDependencies()
	if err == nil {
		t.Error("expected circular dependency validation error, got nil")
	}
}

// TestComputedFields_MultipleRelatedFieldsAndOverlappingDependencies tests multiple computed fields
// that depend on distinct and overlapping related fields on a single model.
func TestComputedFields_MultipleRelatedFieldsAndOverlappingDependencies(t *testing.T) {
	graph := computed.GetGraph()
	graph.Clear()
	defer graph.Clear()

	reg := registry.NewRegistry()

	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"email":        registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	invoiceFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"partner_id":       registry.NewField("partner_id", "many2one", "Partner", false, false, false, "res.partner", "", "", "", nil),
		"partner_country":  registry.NewField("partner_country", "char", "Partner Country", false, true, false, "", "", "", "_compute_country", []string{"partner_id.country_id"}),
		"partner_info":     registry.NewField("partner_info", "char", "Partner Info", false, true, false, "", "", "", "_compute_info", []string{"partner_id.name", "partner_id.email", "partner_id.country_id"}),
		"partner_greeting": registry.NewField("partner_greeting", "char", "Greeting", false, true, false, "", "", "", "_compute_greeting", []string{"partner_id.name"}),
	}
	reg.Register(registry.NewModel("account.invoice", "account_invoice", "Invoice", "", invoiceFields))

	err := RegisterComputedFields(nil, reg)
	if err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}

	// Dependents of partner_id.country_id should be partner_country and partner_info
	countryDependents := graph.GetDependents("partner_id.country_id")
	if len(countryDependents) != 2 {
		t.Fatalf("expected 2 dependents for partner_id.country_id, got %d (%v)", len(countryDependents), countryDependents)
	}

	// Dependents of partner_id.name should be partner_info and partner_greeting
	nameDependents := graph.GetDependents("partner_id.name")
	if len(nameDependents) != 2 {
		t.Fatalf("expected 2 dependents for partner_id.name, got %d (%v)", len(nameDependents), nameDependents)
	}
}

// TestComputedFields_ComplexHierarchy_CompanyPartnerOrder tests a multi-model business hierarchy
// ensuring all computed dependencies and related field paths are properly registered and tracked.
func TestComputedFields_ComplexHierarchy_CompanyPartnerOrder(t *testing.T) {
	graph := computed.GetGraph()
	graph.Clear()
	defer graph.Clear()

	reg := registry.NewRegistry()

	// 1. res.country
	countryFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"code": registry.NewField("code", "char", "Code", true, false, false, "", "", "", "", nil),
	}
	reg.Register(registry.NewModel("res.country", "res_country", "Country", "", countryFields))

	// 2. res.company
	companyFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"currency_id": registry.NewField("currency_id", "many2one", "Currency", false, false, false, "res.currency", "", "", "", nil),
	}
	reg.Register(registry.NewModel("res.company", "res_company", "Company", "", companyFields))

	// 3. res.partner
	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"country_id":   registry.NewField("country_id", "many2one", "Country", false, false, false, "res.country", "", "", "", nil),
		"company_id":   registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	// 4. sale.order
	orderFields := map[string]*registry.Field{
		"id":                 registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":               registry.NewField("name", "char", "Order Reference", true, false, false, "", "", "", "", nil),
		"partner_id":         registry.NewField("partner_id", "many2one", "Customer", true, false, false, "res.partner", "", "", "", nil),
		"company_id":         registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
		"partner_country_id": registry.NewField("partner_country_id", "many2one", "Partner Country", false, true, false, "res.country", "", "", "_compute_partner_country", []string{"partner_id.country_id"}),
		"company_currency":   registry.NewField("company_currency", "many2one", "Company Currency", false, true, false, "res.currency", "", "", "_compute_currency", []string{"company_id.currency_id"}),
	}
	reg.Register(registry.NewModel("sale.order", "sale_order", "Sales Order", "", orderFields))

	// 5. sale.order.line
	lineFields := map[string]*registry.Field{
		"id":                 registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"order_id":           registry.NewField("order_id", "many2one", "Order", true, false, false, "sale.order", "", "", "", nil),
		"quantity":           registry.NewField("quantity", "float", "Quantity", false, false, false, "", "", "", "", nil),
		"price_unit":         registry.NewField("price_unit", "float", "Unit Price", false, false, false, "", "", "", "", nil),
		"price_subtotal":     registry.NewField("price_subtotal", "float", "Subtotal", false, true, false, "", "", "", "_compute_amount", []string{"quantity", "price_unit"}),
		"order_partner_name": registry.NewField("order_partner_name", "char", "Order Customer", false, true, false, "", "", "", "_compute_order_partner", []string{"order_id.partner_id.name"}),
	}
	reg.Register(registry.NewModel("sale.order.line", "sale_order_line", "Sale Order Line", "", lineFields))

	err := RegisterComputedFields(nil, reg)
	if err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}

	// Verify sale.order dependencies
	orderCountryDeps := graph.GetDependencies("sale.order.partner_country_id")
	if len(orderCountryDeps) != 1 || orderCountryDeps[0] != "partner_id.country_id" {
		t.Errorf("expected [partner_id.country_id], got %v", orderCountryDeps)
	}

	orderCurrDeps := graph.GetDependencies("sale.order.company_currency")
	if len(orderCurrDeps) != 1 || orderCurrDeps[0] != "company_id.currency_id" {
		t.Errorf("expected [company_id.currency_id], got %v", orderCurrDeps)
	}

	// Verify sale.order.line multi-hop dependency order_id.partner_id.name
	lineOrderPartnerDeps := graph.GetDependencies("sale.order.line.order_partner_name")
	if len(lineOrderPartnerDeps) != 1 || lineOrderPartnerDeps[0] != "order_id.partner_id.name" {
		t.Errorf("expected [order_id.partner_id.name], got %v", lineOrderPartnerDeps)
	}

	// Verify dependents lookup
	partnerCountryDependents := graph.GetDependents("partner_id.country_id")
	if len(partnerCountryDependents) != 1 || partnerCountryDependents[0] != "sale.order.partner_country_id" {
		t.Errorf("expected [sale.order.partner_country_id], got %v", partnerCountryDependents)
	}
}

// insertORMPartnerRow creates a res_partner row for the ORM-007 tests and
// registers a cleanup that deletes it (LIFO, so children go before parents).
func insertORMPartnerRow(t *testing.T, ctx context.Context, pool *db.Pool, name string, isCompany bool, parentID int64) int64 {
	t.Helper()
	var parent interface{}
	if parentID > 0 {
		parent = parentID
	}
	var id int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO res_partner (name, is_company, parent_id, active) VALUES ($1, $2, $3, true) RETURNING id`,
		name, isCompany, parent).Scan(&id); err != nil {
		t.Fatalf("insert partner %q: %v", name, err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM res_partner WHERE id = $1`, id); err != nil {
			t.Errorf("cleanup partner %d: %v", id, err)
		}
	})
	return id
}

// newPartnerRegistry builds the minimal res.partner model Read needs to
// classify display_name as a computed field.
func newPartnerRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"is_company":   registry.NewField("is_company", "boolean", "Is Company", false, false, false, "", "", "", "", nil),
		"parent_id":    registry.NewField("parent_id", "many2one", "Parent", false, false, false, "res.partner", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, false, false, "", "", "", "_compute_display_name", []string{"name", "parent_id"}),
	}
	if err := reg.Register(registry.NewModel("res.partner", "res_partner", "Partner", "", fields)); err != nil {
		t.Fatalf("register res.partner: %v", err)
	}
	return reg
}

// TestBatchedPartnerPrefixesIntegration pins that the read-wide resolver
// returns exactly what the per-record resolver returns across the
// live-verified cases: a company has no prefix, a child of a company does, a
// grandchild through a contact takes the nearest company, a child of a
// non-company takes its direct parent, a nameless child of a company gives
// "Acme,", a nameless invoice child is named after its type, and company_name
// supplies the prefix only when the chain has no company ancestor.
func TestBatchedPartnerPrefixesIntegration(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	tag := fmt.Sprintf("ORM007Batch-%d", time.Now().UnixNano())

	acme := insertORMPartnerRow(t, ctx, pool, tag+"-Acme", true, 0)
	john := insertORMPartnerRow(t, ctx, pool, tag+"-John", false, acme)
	noname := insertORMPartnerRow(t, ctx, pool, "", false, acme)
	invoice := insertORMPartnerRow(t, ctx, pool, "", false, acme)
	contact := insertORMPartnerRow(t, ctx, pool, tag+"-Contact", false, 0)
	kid := insertORMPartnerRow(t, ctx, pool, tag+"-Kid", false, contact)
	holding := insertORMPartnerRow(t, ctx, pool, tag+"-Holding", true, 0)
	mid := insertORMPartnerRow(t, ctx, pool, tag+"-Mid", false, holding)
	kid2 := insertORMPartnerRow(t, ctx, pool, tag+"-Kid2", false, mid)
	companyNamed := insertORMPartnerRow(t, ctx, pool, "", false, 0)

	records := []map[string]interface{}{
		{"id": acme, "name": tag + "-Acme", "is_company": true},
		{"id": john, "name": tag + "-John", "is_company": false, "parent_id": acme, "company_name": tag + "-Other"},
		{"id": noname, "name": "", "is_company": false, "parent_id": acme},
		{"id": invoice, "name": "", "is_company": false, "parent_id": acme, "type": "invoice"},
		{"id": contact, "name": tag + "-Contact", "is_company": false},
		{"id": kid, "name": tag + "-Kid", "is_company": false, "parent_id": contact},
		{"id": mid, "name": tag + "-Mid", "is_company": false, "parent_id": holding},
		{"id": kid2, "name": tag + "-Kid2", "is_company": false, "parent_id": mid},
		{"id": companyNamed, "name": "", "is_company": false, "company_name": tag + "-Ltd"},
	}
	want := map[int64]string{
		acme:         tag + "-Acme",
		john:         tag + "-Acme, " + tag + "-John",
		noname:       tag + "-Acme,",
		invoice:      tag + "-Acme, Invoice Address",
		contact:      tag + "-Contact",
		kid:          tag + "-Contact, " + tag + "-Kid",
		mid:          tag + "-Holding, " + tag + "-Mid",
		kid2:         tag + "-Holding, " + tag + "-Kid2",
		companyNamed: tag + "-Ltd,",
	}

	prefixes := batchedPartnerPrefixes(ctx, pool, records)
	if len(prefixes) != len(records) {
		t.Fatalf("batchedPartnerPrefixes returned %d entries, want %d", len(prefixes), len(records))
	}
	for _, record := range records {
		id := relationID(record["id"])
		resolved, ok := prefixes[id]
		if !ok {
			t.Errorf("no batched prefix for partner %d", id)
			continue
		}
		// The batch must agree with the single-record resolver it replaces.
		wantPrefix, wantHasPrefix := partnerParentPrefix(ctx, pool, record)
		if resolved.prefix != wantPrefix || resolved.hasPrefix != wantHasPrefix {
			t.Errorf("partner %d batch = (%q, %v), want (%q, %v)",
				id, resolved.prefix, resolved.hasPrefix, wantPrefix, wantHasPrefix)
		}
		if got := partnerDisplayName(record, resolved.prefix, resolved.hasPrefix); got != want[id] {
			t.Errorf("partner %d display_name = %q, want %q", id, got, want[id])
		}
	}
}

// TestPartnerDisplayNameReadIsBatched pins ORM-007: reading several partners
// that request display_name issues one parent-chain query for the whole read,
// not one per record. Before the batch it was n+1; the observer must see a
// single recursive CTE plus the row select.
func TestPartnerDisplayNameReadIsBatched(t *testing.T) {
	// Not parallel: RegisterComputedFields binds the display_name compute in
	// the process-global method registry to the pool passed in. A parallel
	// test re-registering it with the unobserved shared pool reroutes the
	// chain query away from this test's observer, and the count reads 0.
	ctx := context.Background()

	var mu sync.Mutex
	var queries []string
	pool := testutil.SharedTestDBWithQueryObserver(t, func(sql string) {
		mu.Lock()
		queries = append(queries, sql)
		mu.Unlock()
	})

	reg := newPartnerRegistry(t)
	if err := RegisterComputedFields(pool, reg); err != nil {
		t.Fatalf("RegisterComputedFields: %v", err)
	}

	tag := fmt.Sprintf("ORM007Query-%d", time.Now().UnixNano())
	acme := insertORMPartnerRow(t, ctx, pool, tag+"-Acme", true, 0)
	c1 := insertORMPartnerRow(t, ctx, pool, tag+"-One", false, acme)
	c2 := insertORMPartnerRow(t, ctx, pool, tag+"-Two", false, acme)
	c3 := insertORMPartnerRow(t, ctx, pool, tag+"-Three", false, acme)
	ids := []int64{acme, c1, c2, c3}

	mu.Lock()
	queries = nil
	mu.Unlock()

	records, err := operations.Read(ctx, pool, reg, "res.partner", "res_partner", ids, []string{"id", "name", "display_name"})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	mu.Lock()
	captured := append([]string(nil), queries...)
	mu.Unlock()

	recursive, total := 0, 0
	for _, q := range captured {
		total++
		if strings.Contains(strings.ToUpper(q), "WITH RECURSIVE") {
			recursive++
		}
	}
	if recursive != 1 {
		t.Fatalf("expected 1 parent-chain query for a %d-partner read, got %d (total %d)\n--- queries ---\n%s",
			len(records), recursive, total, strings.Join(captured, "\n"))
	}
	if total != 2 {
		t.Errorf("expected 2 queries for a batched display_name read (row select + chain), got %d\n--- queries ---\n%s",
			total, strings.Join(captured, "\n"))
	}

	got := make(map[int64]string, len(records))
	for _, record := range records {
		id := relationID(record["id"])
		label, _ := record["display_name"].(string)
		got[id] = label
	}
	want := map[int64]string{
		acme: tag + "-Acme",
		c1:   tag + "-Acme, " + tag + "-One",
		c2:   tag + "-Acme, " + tag + "-Two",
		c3:   tag + "-Acme, " + tag + "-Three",
	}
	for id, label := range want {
		if got[id] != label {
			t.Errorf("partner %d display_name = %q, want %q", id, got[id], label)
		}
	}
}

// TestActWindowViews pins Odoo 18's IrActionsActWindow._compute_views: the
// views list is the ordered specific bindings followed by a (False, mode) entry
// for each view_mode with no specific view, with a single view_id placed first
// among the missing modes when its type is one of them.
func TestActWindowViews(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		viewMode   string
		specific   []actWindowViewPair
		viewID     int64
		viewIDType string
		want       []interface{}
	}{
		{
			name:     "no specific views falls back to false for every mode",
			viewMode: "kanban,list,form",
			want:     []interface{}{[]interface{}{false, "kanban"}, []interface{}{false, "list"}, []interface{}{false, "form"}},
		},
		{
			name:       "view_id binds the mode matching its view type",
			viewMode:   "list,form",
			viewID:     7,
			viewIDType: "list",
			want:       []interface{}{[]interface{}{int64(7), "list"}, []interface{}{false, "form"}},
		},
		{
			name:       "view_id type absent from view_mode is ignored",
			viewMode:   "list,form",
			viewID:     7,
			viewIDType: "kanban",
			want:       []interface{}{[]interface{}{false, "list"}, []interface{}{false, "form"}},
		},
		{
			name:     "specific bindings seed the list before the false defaults",
			viewMode: "kanban,list,form",
			specific: []actWindowViewPair{{ID: 11, Mode: "list"}},
			want: []interface{}{
				[]interface{}{int64(11), "list"},
				[]interface{}{false, "kanban"},
				[]interface{}{false, "form"},
			},
		},
		{
			name:       "view_id follows specific bindings and precedes false defaults",
			viewMode:   "kanban,list,form",
			specific:   []actWindowViewPair{{ID: 11, Mode: "list"}},
			viewID:     7,
			viewIDType: "kanban",
			want: []interface{}{
				[]interface{}{int64(11), "list"},
				[]interface{}{int64(7), "kanban"},
				[]interface{}{false, "form"},
			},
		},
		{
			name:     "fully bound view_mode has no false entries",
			viewMode: "list,form",
			specific: []actWindowViewPair{{ID: 11, Mode: "list"}, {ID: 12, Mode: "form"}},
			want:     []interface{}{[]interface{}{int64(11), "list"}, []interface{}{int64(12), "form"}},
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := actWindowViews(tc.viewMode, tc.specific, tc.viewID, tc.viewIDType)
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("actWindowViews(%q, %v, %d, %q) = %v, want %v",
					tc.viewMode, tc.specific, tc.viewID, tc.viewIDType, got, tc.want)
			}
		})
	}
}

// TestActWindowSpecificViews pins the decode of the view_ids column: only
// [view_id, view_mode] pairs carry a mode, and anything else contributes
// nothing rather than failing the read.
func TestActWindowSpecificViews(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value interface{}
		want  []actWindowViewPair
	}{
		{"json pairs", `[[11, "list"], [12, "form"]]`, []actWindowViewPair{{ID: 11, Mode: "list"}, {ID: 12, Mode: "form"}}},
		{"json objects", `[{"id": 11}, {"id": 12}]`, nil},
		{"bare ids", `[11, 12]`, nil},
		{"invalid json", `not-json`, nil},
		{"nil", nil, nil},
		{"empty string", "", nil},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := actWindowSpecificViews(tc.value)
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("actWindowSpecificViews(%v) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

// TestRegisterComputedFields_ActWindowViews checks the compute is wired to the
// registered model so a read of ir.actions.act_window.views invokes it.
func TestRegisterComputedFields_ActWindowViews(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()

	partnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "", partnerFields))

	actionFields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"view_mode": registry.NewField("view_mode", "char", "View Mode", false, false, false, "", "", "", "", nil),
		"view_id":   registry.NewField("view_id", "integer", "View ID", false, false, false, "", "", "", "", nil),
		"view_ids":  registry.NewField("view_ids", "text", "View IDs", false, false, false, "", "", "", "", nil),
		"views":     registry.NewField("views", "text", "Views", false, true, false, "", "", "", "_compute_views", []string{"view_mode", "view_id", "view_ids"}),
	}
	actModel := registry.NewModel("ir.actions.act_window", "ir_actions_act_window", "Window Action", "", actionFields)
	reg.Register(actModel)

	if err := RegisterComputedFields(nil, reg); err != nil {
		t.Fatalf("RegisterComputedFields() error = %v", err)
	}
	if _, ok := computed.GetMethodRegistry().Get("ir.actions.act_window", "views"); !ok {
		t.Fatal("views compute was not registered for ir.actions.act_window")
	}
}
