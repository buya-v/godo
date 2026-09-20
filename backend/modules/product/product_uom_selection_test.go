package product

import (
	"testing"

	"github.com/buya-v/godo/internal/testutil"
)

// TestProductUomTypeSelection pins product.uom.uom_type to the pinned
// reference's uom.uom.uom_type options, read over fields_get. Before this slice
// the field declared no options, so validateSelectionValues left it
// unvalidated and a uom row could reach a type no code path expects.
func TestProductUomTypeSelection(t *testing.T) {
	t.Parallel()
	testutil.AssertSelectionValues(t, "product.uom", "uom_type", []testutil.SelectionOption{
		{Value: "bigger", Label: "Bigger than the reference Unit of Measure"},
		{Value: "reference", Label: "Reference Unit of Measure for this category"},
		{Value: "smaller", Label: "Smaller than the reference Unit of Measure"},
	})
}
