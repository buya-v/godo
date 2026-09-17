package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// CRM Tags
	crmTagFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Tag Name", true, false, true, "", "", "", "", nil).SetTranslate(true),
		"color":       registry.NewField("color", "integer", "Color", false, false, true, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.tag", "crm_tag", "CRM Tags", "", crmTagFields),
	); err != nil {
		panic(err)
	}

	// Lost Reason
	crmLostReasonFields := map[string]*registry.Field{
		"id":     registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":   registry.NewField("name", "char", "Description", true, false, true, "", "", "", "", nil).SetTranslate(true),
		"active": registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		// The reference declares leads_count as a non-stored computed integer
		// (crm_lost_reason.py: fields.Integer('Leads Count',
		// compute='_compute_leads_count')) that counts every lead pointing at
		// the reason, archived ones included. crm_methods.go registers the
		// compute behind it.
		"leads_count": registry.NewField("leads_count", "integer", "Leads Count", false, true, false, "", "", "", "_compute_leads_count", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.lost.reason", "crm_lost_reason", "Lost Reasons", "", crmLostReasonFields),
	); err != nil {
		panic(err)
	}
}
