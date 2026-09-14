package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	reg := registry.GetRegistry()

	resCountryFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Country Name", true, false, true, "", "", "", "", nil),
		"code": registry.NewField("code", "char", "Country Code", false, false, true, "", "", "", "", nil),
	}
	if err := reg.Register(
		registry.NewModel("res.country", "res_country", "Countries", "", resCountryFields),
	); err != nil {
		panic(err)
	}

	resCountryStateFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "State Name", true, false, true, "", "", "", "", nil),
		"code":       registry.NewField("code", "char", "State Code", false, false, true, "", "", "", "", nil),
		"country_id": registry.NewField("country_id", "many2one", "Country", false, false, true, "res.country", "", "", "", nil),
	}
	if err := reg.Register(
		registry.NewModel("res.country.state", "res_country_state", "Country States", "", resCountryStateFields),
	); err != nil {
		panic(err)
	}
}
