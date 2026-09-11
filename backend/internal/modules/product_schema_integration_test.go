package modules_test

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"

	// Register real module models so the installer can bootstrap them into
	// ir_model during Install.
	_ "github.com/buya-v/godo/modules/base"
	_ "github.com/buya-v/godo/modules/product"
)

// TestProductInstall_CreatesDescriptionSaleColumn guards the product.product
// description_sale column against regressions where the registry field is
// declared but the module migration does not create it. The sale.order.line
// name default reads this column directly, so a missing column would break
// every create of a line for a product.
func TestProductInstall_CreatesDescriptionSaleColumn(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	discoverer := modules.NewDiscoverer(realModulesDir(t))
	if err := discoverer.Discover(); err != nil {
		t.Fatalf("discover real modules: %v", err)
	}
	loader := modules.NewLoader(discoverer, reg, pool)
	installer := modules.NewInstaller(discoverer, loader, pool, reg)
	sm := modules.NewStateManager(pool)

	// Best-effort cleanup so the schema path is deterministic, and restore the
	// module to an uninstalled state afterwards.
	_ = installer.Uninstall(ctx, "product")
	t.Cleanup(func() {
		_ = installer.Uninstall(ctx, "product")
	})

	if err := installer.Install(ctx, "product"); err != nil {
		t.Fatalf("install product: %v", err)
	}
	assertInstalled(t, sm, "product")

	var dataType string
	if err := pool.QueryRow(ctx, `
		SELECT data_type FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name = 'product_product'
		  AND column_name = 'description_sale'
	`).Scan(&dataType); err != nil {
		t.Fatalf("product_product.description_sale was not created by the product module migration: %v", err)
	}
	if dataType != "text" {
		t.Errorf("product_product.description_sale type = %q, want %q", dataType, "text")
	}

	model, ok := reg.Get("product.product")
	if !ok {
		t.Fatal("product.product is not registered")
	}
	field, ok := model.Fields()["description_sale"]
	if !ok {
		t.Fatal("product.product.description_sale is not registered")
	}
	if field.Type() != "text" {
		t.Errorf("registered description_sale type = %q, want %q", field.Type(), "text")
	}
	if field.Description() != "Sales Description" {
		t.Errorf("registered description_sale label = %q, want %q", field.Description(), "Sales Description")
	}
	if !field.Translate() {
		t.Error("registered description_sale should be translatable, matching the reference")
	}
}
