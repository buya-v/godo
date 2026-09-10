package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// Fields mirror the reference's stored set for res.currency. rate and
	// rate_ids are absent on purpose: they depend on a res.currency.rate model
	// and on resolving a rate for a date from the context, which is separate
	// work. Everything needed to format an amount and to relate a company to
	// its currency is here.
	resCurrencyFields := map[string]*registry.Field{
		"id":                     registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":                   registry.NewField("name", "char", "Currency", true, false, false, "", "", "", "", nil),
		"symbol":                 registry.NewField("symbol", "char", "Symbol", true, false, false, "", "", "", "", nil),
		"full_name":              registry.NewField("full_name", "char", "Name", false, false, false, "", "", "", "", nil),
		"rounding":               registry.NewField("rounding", "float", "Rounding Factor", false, false, false, "", "", "", "", nil),
		"decimal_places":         registry.NewField("decimal_places", "integer", "Decimal Places", false, false, false, "", "", "", "", nil),
		"position":               registry.NewField("position", "selection", "Symbol Position", false, false, false, "", "", "", "", nil),
		"iso_numeric":            registry.NewField("iso_numeric", "integer", "ISO Numeric Code", false, false, false, "", "", "", "", nil),
		"currency_unit_label":    registry.NewField("currency_unit_label", "char", "Currency Unit", false, false, false, "", "", "", "", nil),
		"currency_subunit_label": registry.NewField("currency_subunit_label", "char", "Currency Subunit", false, false, false, "", "", "", "", nil),
		"active":                 registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date":            registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":             registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":             registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":              registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}

	// The reference models the symbol's placement as a two-value selection, so
	// a write outside it is rejected rather than stored.
	resCurrencyFields["position"].SetSelection(
		"before", "Before Amount",
		"after", "After Amount",
	)

	if err := registry.GetRegistry().Register(
		registry.NewModel("res.currency", "res_currency", "Currency", "", resCurrencyFields),
	); err != nil {
		panic(err)
	}
}
