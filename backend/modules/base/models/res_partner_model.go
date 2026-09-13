package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	resPartnerFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"email":      registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"phone":      registry.NewField("phone", "char", "Phone", false, false, false, "", "", "", "", nil),
		"address":    registry.NewField("address", "char", "Address", false, false, false, "", "", "", "", nil),
		"city":       registry.NewField("city", "char", "City", false, false, false, "", "", "", "", nil),
		"country":    registry.NewField("country", "char", "Country", false, false, false, "", "", "", "", nil),
		"website":    registry.NewField("website", "char", "Website", false, false, false, "", "", "", "", nil),
		"is_company": registry.NewField("is_company", "boolean", "Is Company", false, false, false, "", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
		// Partner hierarchy, as in Odoo: a many2one to res.partner. The domain
		// parser's child_of/parent_of CTEs resolve through this column.
		"parent_id":    registry.NewField("parent_id", "many2one", "Parent Company", false, false, true, "res.partner", "", "", "", nil),
		"active":       registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name", "parent_id"}),
		"create_date":  registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":   registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":   registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":    registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	resPartner := registry.NewModel("res.partner", "res_partner", "Partners", "", resPartnerFields)
	// Odoo's res.partner overrides name_create to parse "Name <email@example.com>"
	// and populate both name and email; the generic write-only-name behaviour is
	// not enough for the many2one "Create" dialog.
	resPartner.SetNameCreate(resPartnerNameCreateValues)
	// The reference searches res.partner through its stored `_rec_names_search`
	// (complete_name, email, ref, vat, company_registry) plus the name
	// components. godo has no stored complete_name, so a display_name search is
	// translated to the columns display_name is composed from: the name, and the
	// parent's name for the "Company, Contact" prefix.
	resPartner.SetNameSearchFields("name", "parent_id.name")
	if err := registry.GetRegistry().Register(resPartner); err != nil {
		panic(err)
	}
}
