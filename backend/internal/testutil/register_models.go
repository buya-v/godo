package testutil

import (
	"testing"

	"godo/internal/orm/registry"
)

// RegisterTestModels registers a set of common models used in tests
// with the provided registry. This ensures tests use the correct model
// definition process (via constructors) and avoids duplication.
func RegisterTestModels(t *testing.T, reg *registry.Registry) {
	// Clear registry to avoid conflicts with previous tests
	// NOTE: This might be problematic if tests are run in parallel
	// For now, it's acceptable for sequential testing
	reg.Clear()

	// Register res.users model
	resUserFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"login": registry.NewField("login", "char", "Login", true, false, false, "", "", "", "", nil),
		"email": registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"password": registry.NewField("password", "char", "Password", false, false, false, "", "", "", "", nil),
		"active": registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
	}
	if err := reg.Register(
		registry.NewModel("res.users", "res_users", "Users", "", resUserFields),
	); err != nil {
		t.Fatalf("Failed to register res.users model for test: %v", err)
	}

	// Register ir.model model (needed for many2one relations)
	irModelFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Model Name", true, false, false, "", "", "", "", nil),
		"model": registry.NewField("model", "char", "Model Technical Name", true, false, false, "", "", "", "", nil),
	}
	if err := reg.Register(
		registry.NewModel("ir.model", "ir_model", "Models", "", irModelFields),
	); err != nil {
		t.Fatalf("Failed to register ir.model model for test: %v", err)
	}

	// Register res.partner model with all necessary fields for UAT tests
	resPartnerFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Partner Name", true, false, false, "", "", "", "", nil),
		"email":      registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"phone":      registry.NewField("phone", "char", "Phone", false, false, false, "", "", "", "", nil),
		"active":     registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"is_company": registry.NewField("is_company", "boolean", "Is Company", false, false, false, "", "", "", "", nil),
	}
	if err := reg.Register(
		registry.NewModel("res.partner", "res_partner", "Partners", "", resPartnerFields),
	); err != nil {
		t.Fatalf("Failed to register res.partner model for test: %v", err)
	}
}
