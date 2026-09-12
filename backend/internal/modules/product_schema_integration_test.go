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

// TestProductInstall_CreatesIsStorableColumn guards the product.product
// is_storable column and its type-driven reset against regressions where the
// registry field is declared but the module migration does not create the
// column or the trigger. The stocked-product paths in the stock differentials
// read this field, so its absence made every product look like a service.
//
// Reference behavior (probed live on the pinned godo_ref_apps): default_get
// returns is_storable false for the default type consu; an explicit true is
// kept on create and on any write that does not change type; changing type
// away from 'consu' resets it to false, while changing back to 'consu' does
// not restore it.
func TestProductInstall_CreatesIsStorableColumn(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	discoverer := modules.NewDiscoverer(realModulesDir(t))
	if err := discoverer.Discover(); err != nil {
		t.Fatalf("discover real modules: %v", err)
	}
	loader := modules.NewLoader(discoverer, reg, pool)
	installer := modules.NewInstaller(discoverer, loader, pool, reg)

	_ = installer.Uninstall(ctx, "product")
	t.Cleanup(func() {
		_ = installer.Uninstall(ctx, "product")
	})

	if err := installer.Install(ctx, "product"); err != nil {
		t.Fatalf("install product: %v", err)
	}

	var dataType, columnDefault string
	if err := pool.QueryRow(ctx, `
		SELECT data_type, column_default FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name = 'product_product'
		  AND column_name = 'is_storable'
	`).Scan(&dataType, &columnDefault); err != nil {
		t.Fatalf("product_product.is_storable was not created by the product module migration: %v", err)
	}
	if dataType != "boolean" {
		t.Errorf("product_product.is_storable type = %q, want %q", dataType, "boolean")
	}
	if columnDefault != "false" {
		t.Errorf("product_product.is_storable default = %q, want %q", columnDefault, "false")
	}

	model, ok := reg.Get("product.product")
	if !ok {
		t.Fatal("product.product is not registered")
	}
	field, ok := model.Fields()["is_storable"]
	if !ok {
		t.Fatal("product.product.is_storable is not registered")
	}
	if field.Type() != "boolean" {
		t.Errorf("registered is_storable type = %q, want %q", field.Type(), "boolean")
	}
	if field.Description() != "Track Inventory" {
		t.Errorf("registered is_storable label = %q, want %q", field.Description(), "Track Inventory")
	}
	if field.Help() != "A storable product is a product for which you manage stock." {
		t.Errorf("registered is_storable help = %q, want the reference help text", field.Help())
	}
	if field.Required() || field.Readonly() {
		t.Errorf("registered is_storable required=%v readonly=%v, want false/false", field.Required(), field.Readonly())
	}

	readState := func(id int64) (string, bool) {
		t.Helper()
		var typ string
		var storable bool
		if err := pool.QueryRow(ctx,
			`SELECT type, is_storable FROM product_product WHERE id = $1`, id).Scan(&typ, &storable); err != nil {
			t.Fatalf("read product_product %d: %v", id, err)
		}
		return typ, storable
	}
	insert := func(name, typ string, storable bool) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx,
			`INSERT INTO product_product (name, type, is_storable) VALUES ($1, $2, $3) RETURNING id`,
			name, typ, storable).Scan(&id); err != nil {
			t.Fatalf("insert product_product %q: %v", name, err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(ctx, `DELETE FROM product_product WHERE id = $1`, id)
		})
		return id
	}
	update := func(id int64, sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, id); err != nil {
			t.Fatalf("update product_product %d (%s): %v", id, sql, err)
		}
	}

	// A bare insert takes the column default (false) and the type default.
	var bare int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO product_product (name) VALUES ('ZQ7ISH-bare') RETURNING id`).Scan(&bare); err != nil {
		t.Fatalf("insert bare product: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM product_product WHERE id = $1`, bare)
	})
	if typ, st := readState(bare); typ != "consu" || st {
		t.Errorf("bare insert = (type %q, is_storable %v), want (consu, false)", typ, st)
	}

	svc := insert("ZQ7ISH-svc", "service", true)
	if typ, st := readState(svc); typ != "service" || !st {
		t.Errorf("insert type=service is_storable=true = (type %q, is_storable %v), want (service, true)", typ, st)
	}
	update(svc, `UPDATE product_product SET name = 'ZQ7ISH-svc-renamed' WHERE id = $1`)
	if typ, st := readState(svc); typ != "service" || !st {
		t.Errorf("after unrelated update = (type %q, is_storable %v), want (service, true)", typ, st)
	}
	update(svc, `UPDATE product_product SET type = 'consu' WHERE id = $1`)
	if typ, st := readState(svc); typ != "consu" || !st {
		t.Errorf("type service->consu = (type %q, is_storable %v), want (consu, true)", typ, st)
	}
	update(svc, `UPDATE product_product SET type = 'service' WHERE id = $1`)
	if typ, st := readState(svc); typ != "service" || st {
		t.Errorf("type consu->service must reset is_storable = (type %q, is_storable %v), want (service, false)", typ, st)
	}
	update(svc, `UPDATE product_product SET is_storable = TRUE WHERE id = $1`)
	if typ, st := readState(svc); typ != "service" || !st {
		t.Errorf("setting is_storable=true on a service product = (type %q, is_storable %v), want (service, true)", typ, st)
	}
}
