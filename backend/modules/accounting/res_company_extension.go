package accounting

import (
	"github.com/buya-v/godo/internal/orm/registry"

	// Ensure res.company is registered before this package's init() extends it.
	// The reference defines incoterm_id in the account module
	// (account/models/company.py, `_inherit = 'res.company'`), so the field
	// belongs to accounting even though the column lives on res_company. Base
	// cannot declare it: base does not depend on accounting, and a relation to
	// account.incoterms would make a base-only registry rebuild fail.
	_ "github.com/buya-v/godo/modules/base/models"
)

func init() {
	// res.company.incoterm_id is the company-level default Incoterm, the value
	// account.move._compute_incoterm copies onto an outbound invoice. The
	// column is added by base migration 000007.
	if err := registry.GetRegistry().Extend("res.company", map[string]*registry.Field{
		"incoterm_id": registry.NewField("incoterm_id", "many2one", "Default incoterm", false, false, true, "account.incoterms", "", "International Commercial Terms are a series of predefined commercial terms used in international transactions.", "", nil),
	}); err != nil {
		panic(err)
	}
}
