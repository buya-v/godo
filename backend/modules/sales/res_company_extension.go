package sales

import (
	"github.com/buya-v/godo/internal/orm/registry"

	// Ensure res.company is registered before this package's init() extends
	// it. The reference defines quotation_validity_days in the sale module
	// (`_inherit = 'res.company'`), so the field belongs to sales even though
	// the column lives on res_company.
	_ "github.com/buya-v/godo/modules/base/models"
)

func init() {
	// The reference adds quotation_validity_days at 30 with a non-negative
	// check (addons/sale/models/res_company.py); the column default in the
	// core migration matches. sale.order._compute_validity_date reads it.
	if err := registry.GetRegistry().Extend("res.company", map[string]*registry.Field{
		"quotation_validity_days": registry.NewField("quotation_validity_days", "integer", "Default Quotation Validity", false, false, true, "", "", "", "", nil),
	}); err != nil {
		panic(err)
	}
}
