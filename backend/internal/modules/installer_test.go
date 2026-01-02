package modules

import (
	"context"
	"testing"

	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestBootstrapModuleModels(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	// Create registry and register a test model
	reg := registry.GetRegistry()
	testModel := registry.NewModel(
		"test.product",
		"test_product",
		"Test Product Model",
		"manual",
		map[string]*registry.Field{
			"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		},
	)
	if err := reg.Register(testModel); err != nil {
		t.Fatalf("Failed to register test model: %v", err)
	}

	// Create installer with registry
	discoverer := NewDiscoverer("./test_modules")
	loader := NewLoader(discoverer, reg, dbPool)
	installer := NewInstaller(discoverer, loader, dbPool, reg)

	// Test BootstrapModuleModels
	err := installer.BootstrapModuleModels(ctx, "test")
	if err != nil {
		t.Fatalf("BootstrapModuleModels failed: %v", err)
	}

	// Verify model was inserted
	var count int
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_model WHERE model = 'test.product'
	`).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query ir_model: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 model entry, got %d", count)
	}

	// Test idempotency - should not error on second call
	err = installer.BootstrapModuleModels(ctx, "test")
	if err != nil {
		t.Fatalf("BootstrapModuleModels failed on second call: %v", err)
	}

	// Verify still only one entry
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_model WHERE model = 'test.product'
	`).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query ir_model: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 model entry after second call, got %d", count)
	}
}

func TestBootstrapModuleModelsWithEmptyRegistry(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	discoverer := NewDiscoverer("./test_modules")
	loader := NewLoader(discoverer, registry.GetRegistry(), dbPool)
	installer := NewInstaller(discoverer, loader, dbPool, nil) // nil registry

	// Should not error with nil registry
	err := installer.BootstrapModuleModels(ctx, "test")
	if err != nil {
		t.Fatalf("BootstrapModuleModels should handle nil registry gracefully: %v", err)
	}
}

func TestBootstrapModuleModelsFiltersByModule(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	reg := registry.GetRegistry()

	// Register models from different modules
	productModel := registry.NewModel(
		"product.product",
		"product_product",
		"Product",
		"manual",
		map[string]*registry.Field{},
	)
	reg.Register(productModel)

	saleModel := registry.NewModel(
		"sale.order",
		"sale_order",
		"Sale Order",
		"manual",
		map[string]*registry.Field{},
	)
	reg.Register(saleModel)

	discoverer := NewDiscoverer("./test_modules")
	loader := NewLoader(discoverer, reg, dbPool)
	installer := NewInstaller(discoverer, loader, dbPool, reg)

	// Bootstrap only product module
	err := installer.BootstrapModuleModels(ctx, "product")
	if err != nil {
		t.Fatalf("BootstrapModuleModels failed: %v", err)
	}

	// Verify only product models were inserted
	var productCount, saleCount int
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_model WHERE model = 'product.product'
	`).Scan(&productCount)
	if err != nil {
		t.Fatalf("Failed to query product model: %v", err)
	}

	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_model WHERE model = 'sale.order'
	`).Scan(&saleCount)
	if err != nil {
		t.Fatalf("Failed to query sale model: %v", err)
	}

	if productCount != 1 {
		t.Errorf("Expected 1 product model entry, got %d", productCount)
	}
	if saleCount != 0 {
		t.Errorf("Expected 0 sale model entries, got %d", saleCount)
	}
}

