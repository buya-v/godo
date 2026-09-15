package models

import "github.com/buya-v/godo/internal/orm/registry"

// res.partner.industry mirrors the pinned Odoo 18 reference's base model of the
// same name. The reference ships it in base with 21 seeded industries (xmlids
// base.res_partner_industry_A .. _U) and makes res.partner.industry_id a
// commercial field, so a contact's industry is delegated to its commercial
// partner like vat and company_registry. Only the three stored fields the
// reference declares are modelled here; display_name is computed there and is
// derived by godo from name.
func init() {
	resPartnerIndustryFields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":      registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		"full_name": registry.NewField("full_name", "char", "Full Name", false, false, true, "", "", "", "", nil),
		"active":    registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("res.partner.industry", "res_partner_industry", "Industries", "", resPartnerIndustryFields),
	); err != nil {
		panic(err)
	}
}
