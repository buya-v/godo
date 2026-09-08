package models

import (
	"github.com/buya-v/godo/internal/orm/registry"

	// Ensure the base module's model definitions (res.partner) are registered
	// before this package's init() runs. Go guarantees an imported package's
	// init() completes before the importing package's init() begins, which makes
	// this _inherit extension deterministic despite Go's otherwise unspecified
	// cross-package initialization order.
	_ "github.com/buya-v/godo/modules/base/models"
)

func init() {
	// CRM extends the base partner model using Odoo extension inheritance
	// (`_inherit = 'res.partner'`): fields are added to the existing model in
	// place rather than creating a new model or table.
	if err := registry.GetRegistry().Extend("res.partner", map[string]*registry.Field{
		"opportunity_count": registry.NewField("opportunity_count", "integer", "Opportunity Count", false, false, false, "", "", "", "", nil),
	}); err != nil {
		panic(err)
	}
}
