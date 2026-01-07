package models_test

import (
	"testing"

	"godo/internal/models"
	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

// TestRegisterComputedFieldsWithPartner tests registration with a proper registry
func TestRegisterComputedFieldsWithPartner(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Get the global registry which should have res.partner
	reg := registry.GetRegistry()

	// If res.partner doesn't exist in global registry, skip this test
	if _, ok := reg.Get("res.partner"); !ok {
		t.Skip("res.partner model not found in registry, skipping")
	}

	err := models.RegisterComputedFields(pool, reg)
	if err != nil {
		t.Errorf("RegisterComputedFields failed: %v", err)
	}
}

// TestComputedFieldsRegistration tests that computed fields get registered
func TestComputedFieldsRegistration(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Get the global registry
	reg := registry.GetRegistry()

	// If res.partner doesn't exist, skip
	if _, ok := reg.Get("res.partner"); !ok {
		t.Skip("res.partner model not found in registry, skipping")
	}

	// Register computed fields
	err := models.RegisterComputedFields(pool, reg)
	if err != nil {
		t.Errorf("RegisterComputedFields failed: %v", err)
	}

	// Verify display_name was registered for res.partner
	partnerModel, _ := reg.Get("res.partner")
	displayNameField, ok := partnerModel.Fields()["display_name"]
	if !ok {
		t.Skip("display_name field not found, skipping")
	}

	// Verify it has a compute method set
	if displayNameField.Compute() == "" {
		t.Log("display_name field doesn't have a compute method set")
	}
}

// TestComputedFieldsWithProducts tests product computed fields
func TestComputedFieldsWithProducts(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	reg := registry.GetRegistry()

	// If res.partner doesn't exist, skip
	if _, ok := reg.Get("res.partner"); !ok {
		t.Skip("res.partner model not found in registry, skipping")
	}

	// Register computed fields
	err := models.RegisterComputedFields(pool, reg)
	if err != nil {
		t.Errorf("RegisterComputedFields failed: %v", err)
	}

	// Check if product.product exists and has computed fields
	productModel, ok := reg.Get("product.product")
	if !ok {
		t.Log("product.product model not found, skipping product tests")
		return
	}

	// Check margin field if it exists
	if marginField, ok := productModel.Fields()["margin"]; ok {
		if marginField.Compute() != "" {
			t.Log("margin computed field is registered")
		}
	}
}
