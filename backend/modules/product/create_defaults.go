package product

import (
	"context"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	// The reference's product.template.list_price declares default=1.0, and
	// product.product inherits it (delegated via product_tmpl_id), so a
	// variant created with only a name gets 1.0. godo's column default is
	// 0.0, so without this hook a create that omits list_price stores the
	// wrong value. standard_price has no reference default (it is a stored
	// company-dependent field on product.product), so 0.0 is already right.
	operations.RegisterCreateDefaults("product.product", defaultProductListPrice)
}

// defaultProductListPrice applies the reference default only when the client
// omitted list_price. An explicit value, including an explicit zero, is the
// caller's data and is preserved, matching Odoo's _add_missing_default_values.
func defaultProductListPrice(_ context.Context, _ *db.Pool, _ *registry.Registry, values map[string]interface{}) error {
	if _, exists := values["list_price"]; !exists {
		values["list_price"] = 1.0
	}
	return nil
}
