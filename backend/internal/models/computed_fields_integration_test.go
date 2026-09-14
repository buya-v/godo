package models_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/models"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// integrationSetupOnce guards the global-registry setup these tests share.
// Every test in this file calls t.Parallel() on registry.GetRegistry(), so the
// models must be registered and the compute methods wired exactly once: a
// second run would race on the models' onchange handlers.
var (
	integrationSetupOnce sync.Once
	integrationSetupErr  error
)

// setupIntegrationRegistry makes the global registry usable by the
// computed-field integration tests. It registers the minimal res.users,
// ir.model and res.partner declarations via testutil.RegisterTestModels (which
// carries the parent_id, type, company_name and display_name fields
// RegisterComputedFields reads) plus a minimal product.product, then registers
// the compute methods themselves. The result is cached so parallel tests do not
// re-run the registration.
func setupIntegrationRegistry(t *testing.T, pool *db.Pool) error {
	t.Helper()
	integrationSetupOnce.Do(func() {
		reg := registry.GetRegistry()
		testutil.RegisterTestModels(t, reg)

		if !reg.Exists("product.product") {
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
			err := reg.Register(registry.NewModel("product.product", "product_product", "Products", "", productFields))
			if err != nil && !strings.Contains(err.Error(), "already registered") {
				integrationSetupErr = err
				return
			}
		}

		integrationSetupErr = models.RegisterComputedFields(pool, reg)
	})
	return integrationSetupErr
}

// TestRegisterComputedFieldsWithPartner tests registration with a proper registry
func TestRegisterComputedFieldsWithPartner(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	reg := registry.GetRegistry()
	if err := setupIntegrationRegistry(t, pool); err != nil {
		t.Fatalf("RegisterComputedFields failed: %v", err)
	}

	partnerModel, ok := reg.Get("res.partner")
	if !ok {
		t.Fatal("res.partner model not found in registry after RegisterComputedFields")
	}
	displayNameField, ok := partnerModel.Fields()["display_name"]
	if !ok {
		t.Fatal("res.partner display_name field not found after RegisterComputedFields")
	}
	if displayNameField.Compute() == "" {
		t.Fatal("res.partner display_name has no compute method after RegisterComputedFields")
	}
}

// TestComputedFieldsRegistration tests that computed fields get registered
func TestComputedFieldsRegistration(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	reg := registry.GetRegistry()
	if err := setupIntegrationRegistry(t, pool); err != nil {
		t.Fatalf("RegisterComputedFields failed: %v", err)
	}

	// display_name must exist on res.partner and carry a compute method.
	partnerModel, ok := reg.Get("res.partner")
	if !ok {
		t.Fatal("res.partner model not found in registry after RegisterComputedFields")
	}
	displayNameField, ok := partnerModel.Fields()["display_name"]
	if !ok {
		t.Fatal("res.partner display_name field not found after RegisterComputedFields")
	}
	if displayNameField.Compute() == "" {
		t.Fatal("res.partner display_name has no compute method set")
	}

	// The field's compute implementation must actually be registered, not just
	// named in the field declaration.
	if _, ok := computed.GetMethodRegistry().Get("res.partner", "display_name"); !ok {
		t.Fatal("res.partner display_name compute method not registered")
	}
}

// TestComputedFieldsWithProducts tests product computed fields
func TestComputedFieldsWithProducts(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	reg := registry.GetRegistry()
	if err := setupIntegrationRegistry(t, pool); err != nil {
		t.Fatalf("RegisterComputedFields failed: %v", err)
	}

	productModel, ok := reg.Get("product.product")
	if !ok {
		t.Fatal("product.product model not found in registry after RegisterComputedFields")
	}

	marginField, ok := productModel.Fields()["margin"]
	if !ok {
		t.Fatal("product.product margin field not found after RegisterComputedFields")
	}
	if marginField.Compute() == "" {
		t.Fatal("product.product margin has no compute method set")
	}
	if _, ok := computed.GetMethodRegistry().Get("product.product", "margin"); !ok {
		t.Fatal("product.product margin compute method not registered")
	}
}
