package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// Fields mirror the reference's stored set for res.currency. rate and
	// rate_ids are absent on purpose: they depend on a res.currency.rate model
	// and on resolving a rate for a date from the context, which is separate
	// work. Everything needed to format an amount and to relate a company to
	// its currency is here.
	resCurrencyFields := map[string]*registry.Field{
		"id":                     registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":                   registry.NewField("name", "char", "Currency", true, false, true, "", "", "", "", nil),
		"symbol":                 registry.NewField("symbol", "char", "Symbol", true, false, true, "", "", "", "", nil),
		"full_name":              registry.NewField("full_name", "char", "Name", false, false, true, "", "", "", "", nil),
		"rounding":               registry.NewField("rounding", "float", "Rounding Factor", false, false, true, "", "", "", "", nil),
		"decimal_places":         registry.NewField("decimal_places", "integer", "Decimal Places", false, false, true, "", "", "", "", nil),
		"position":               registry.NewField("position", "selection", "Symbol Position", false, false, true, "", "", "", "", nil),
		"iso_numeric":            registry.NewField("iso_numeric", "integer", "ISO Numeric Code", false, false, true, "", "", "", "", nil),
		"currency_unit_label":    registry.NewField("currency_unit_label", "char", "Currency Unit", false, false, true, "", "", "", "", nil),
		"currency_subunit_label": registry.NewField("currency_subunit_label", "char", "Currency Subunit", false, false, true, "", "", "", "", nil),
		"active":                 registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date":            registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":             registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":             registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":              registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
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
