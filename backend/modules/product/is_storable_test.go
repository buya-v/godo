package product

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestIsStorableFieldMetadata pins the registry declaration of
// product.product.is_storable to the reference's product.template field: a
// plain boolean labelled "Track Inventory" with the reference help text, not
// required and not readonly. The migration-created column, its default and its
// type-driven reset are exercised against PostgreSQL in
// internal/modules (TestProductInstall_CreatesIsStorableColumn) and against the
// pinned reference in internal/compatdiff (TestProductIsStorableDifferential).
func TestIsStorableFieldMetadata(t *testing.T) {
	t.Parallel()
	model, ok := registry.GetRegistry().Get("product.product")
	if !ok {
		t.Fatal("product.product is not registered")
	}
	field, ok := model.Fields()["is_storable"]
	if !ok {
		t.Fatal("product.product.is_storable is not registered")
	}
	if got := field.Type(); got != "boolean" {
		t.Errorf("is_storable type = %q, want %q", got, "boolean")
	}
	if got := field.Description(); got != "Track Inventory" {
		t.Errorf("is_storable label = %q, want %q", got, "Track Inventory")
	}
	if got := field.Help(); got != "A storable product is a product for which you manage stock." {
		t.Errorf("is_storable help = %q, want the reference help text", got)
	}
	if field.Required() || field.Readonly() {
		t.Errorf("is_storable required=%v readonly=%v, want false/false", field.Required(), field.Readonly())
	}
}

// TestProductTypeSelection pins product.product.type to the pinned reference's
// product.template.type options and proves the annotation rejects a value
// outside the list while accepting every declared one.
func TestProductTypeSelection(t *testing.T) {
	testutil.AssertSelectionValues(t, "product.product", "type", []testutil.SelectionOption{
		{Value: "consu", Label: "Goods"},
		{Value: "service", Label: "Service"},
		{Value: "combo", Label: "Combo"},
	})
}
