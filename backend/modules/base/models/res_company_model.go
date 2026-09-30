package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	resCompanyFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":             registry.NewField("name", "char", "Organisation Name", true, false, true, "", "", "", "", nil),
		"email":            registry.NewField("email", "char", "Email", false, false, true, "", "", "", "", nil),
		"phone":            registry.NewField("phone", "char", "Phone", false, false, true, "", "", "", "", nil),
		"website":          registry.NewField("website", "char", "Website", false, false, true, "", "", "", "", nil),
		"logo":             registry.NewField("logo", "char", "Logo URL", false, false, true, "", "", "", "", nil),
		"vat":              registry.NewField("vat", "char", "Tax ID", false, false, true, "", "", "", "", nil),
		"company_registry": registry.NewField("company_registry", "char", "Organisation Registry", false, false, true, "", "", "", "", nil),
		// REF-001j: a deliberate godo-only classification -- the scoping entity
		// may be a company, a government body or a non-governmental
		// institution, and the pinned reference declares no field that records
		// which, so there is no reference vocabulary to copy. The options are
		// declared from day one so validateSelectionValues rejects anything
		// else on create and write; an un-annotated selection field would
		// accept any value. The column is backfilled to 'company' first (see
		// base migration 000017). Label matches ORM-001e's "Organisation".
		"organisation_type": registry.NewField("organisation_type", "selection", "Organisation Type", false, false, true, "", "", "", "", nil).
			SetSelection(
				"company", "Company",
				"government", "Government",
				"ngo", "Non-Governmental",
				"other", "Other",
			),
		"active": registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		// The column has existed since the initial schema and the company views
		// already render it, but the field was never registered and res.currency
		// did not exist, so it resolved to nothing. Left optional where the
		// reference makes it required: existing rows predate the currency table.
		"currency_id": registry.NewField("currency_id", "many2one", "Currency", false, false, true, "res.currency", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("res.company", "res_company", "Organisations", "", resCompanyFields),
	); err != nil {
		panic(err)
	}
}
