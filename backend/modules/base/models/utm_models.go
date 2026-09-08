package models

import "github.com/buya-v/godo/internal/orm/registry"

// UTM models are registered in the base module because godo does not yet ship a
// dedicated utm module. They are referenced by crm.lead's campaign_id/medium_id/
// source_id many2one fields and must exist in the registry for relation
// validation to pass. They mirror Odoo's utm.source, utm.medium, and utm.campaign
// models with a minimal scoped field set.
func init() {
	reg := registry.GetRegistry()

	for _, spec := range []struct {
		name        string
		table       string
		description string
	}{
		{"utm.source", "utm_source", "UTM Sources"},
		{"utm.medium", "utm_medium", "UTM Mediums"},
		{"utm.campaign", "utm_campaign", "UTM Campaigns"},
	} {
		fields := map[string]*registry.Field{
			"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		}
		if err := reg.Register(
			registry.NewModel(spec.name, spec.table, spec.description, "", fields),
		); err != nil {
			panic(err)
		}
	}
}
