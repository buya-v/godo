package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	resCompanyFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":             registry.NewField("name", "char", "Company Name", true, false, false, "", "", "", "", nil),
		"email":            registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"phone":            registry.NewField("phone", "char", "Phone", false, false, false, "", "", "", "", nil),
		"website":          registry.NewField("website", "char", "Website", false, false, false, "", "", "", "", nil),
		"logo":             registry.NewField("logo", "char", "Logo URL", false, false, false, "", "", "", "", nil),
		"vat":              registry.NewField("vat", "char", "Tax ID", false, false, false, "", "", "", "", nil),
		"company_registry": registry.NewField("company_registry", "char", "Company Registry", false, false, false, "", "", "", "", nil),
		"active":           registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		// The column has existed since the initial schema and the company views
		// already render it, but the field was never registered and res.currency
		// did not exist, so it resolved to nothing. Left optional where the
		// reference makes it required: existing rows predate the currency table.
		"currency_id": registry.NewField("currency_id", "many2one", "Currency", false, false, false, "res.currency", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("res.company", "res_company", "Companies", "", resCompanyFields),
	); err != nil {
		panic(err)
	}
}
