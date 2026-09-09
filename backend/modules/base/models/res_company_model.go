package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	resCompanyFields := map[string]*registry.Field{
		"id":                  registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":                registry.NewField("name", "char", "Company Name", true, false, false, "", "", "", "", nil),
		"email":               registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"phone":               registry.NewField("phone", "char", "Phone", false, false, false, "", "", "", "", nil),
		"website":             registry.NewField("website", "char", "Website", false, false, false, "", "", "", "", nil),
		"logo":                registry.NewField("logo", "char", "Logo URL", false, false, false, "", "", "", "", nil),
		"tax_id":              registry.NewField("tax_id", "char", "Tax ID", false, false, false, "", "", "", "", nil),
		"registration_number": registry.NewField("registration_number", "char", "Registration Number", false, false, false, "", "", "", "", nil),
		"active":              registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"created_at":          registry.NewField("created_at", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"updated_at":          registry.NewField("updated_at", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("res.company", "res_company", "Companies", "", resCompanyFields),
	); err != nil {
		panic(err)
	}
}
