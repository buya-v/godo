package testutil

import (
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

// RegisterTestModels registers a set of common models used in tests
// with the provided registry. This ensures tests use the correct model
// definition process (via constructors) and avoids duplication.
//
// For parallel tests, use NewTestContext() which creates an isolated registry,
// then call RegisterTestModels on that registry.
func RegisterTestModels(t *testing.T, reg *registry.Registry) {
	t.Helper()
	// NOTE: We no longer clear the registry here to support parallel tests.
	// Tests using NewTestContext() get a fresh, isolated registry.
	// Tests using the global registry should ensure they don't conflict.

	// Register res.users model (ignore if already registered)
	resUserFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"login":    registry.NewField("login", "char", "Login", true, false, false, "", "", "", "", nil),
		"email":    registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"password": registry.NewField("password", "char", "Password", false, false, false, "", "", "", "", nil),
		"active":   registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
	}
	if !reg.Exists("res.users") {
		if err := reg.Register(
			registry.NewModel("res.users", "res_users", "Users", "", resUserFields),
		); err != nil && !strings.Contains(err.Error(), "already registered") {
			t.Fatalf("Failed to register res.users model for test: %v", err)
		}
	}

	// Register ir.model model (needed for many2one relations)
	irModelFields := map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Model Name", true, false, false, "", "", "", "", nil),
		"model": registry.NewField("model", "char", "Model Technical Name", true, false, false, "", "", "", "", nil),
	}
	if !reg.Exists("ir.model") {
		if err := reg.Register(
			registry.NewModel("ir.model", "ir_model", "Models", "", irModelFields),
		); err != nil && !strings.Contains(err.Error(), "already registered") {
			t.Fatalf("Failed to register ir.model model for test: %v", err)
		}
	}

	// Register res.partner model with all necessary fields for UAT tests.
	// parent_id, type, company_name and display_name mirror the fields
	// RegisterComputedFields reads when it wires res.partner's display_name
	// compute, so tests on the global registry can run that registration.
	resPartnerFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Partner Name", true, false, false, "", "", "", "", nil),
		"email":        registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"phone":        registry.NewField("phone", "char", "Phone", false, false, false, "", "", "", "", nil),
		"city":         registry.NewField("city", "char", "City", false, false, false, "", "", "", "", nil),
		"active":       registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"is_company":   registry.NewField("is_company", "boolean", "Is Company", false, false, false, "", "", "", "", nil),
		"company_name": registry.NewField("company_name", "char", "Company Name", false, false, false, "", "", "", "", nil),
		"parent_id":    registry.NewField("parent_id", "many2one", "Parent Company", false, false, false, "res.partner", "", "", "", nil),
		"type": registry.NewField("type", "selection", "Address Type", false, false, false, "", "", "", "", nil).
			SetSelection("contact", "Contact", "invoice", "Invoice Address", "delivery", "Delivery Address", "other", "Other Address"),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name", "parent_id"}),
	}
	if !reg.Exists("res.partner") {
		if err := reg.Register(
			registry.NewModel("res.partner", "res_partner", "Partners", "", resPartnerFields),
		); err != nil && !strings.Contains(err.Error(), "already registered") {
			t.Fatalf("Failed to register res.partner model for test: %v", err)
		}
	}
}
