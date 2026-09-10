package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// CRM Tags
	crmTagFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Tag Name", true, false, false, "", "", "", "", nil).SetTranslate(true),
		"color":       registry.NewField("color", "integer", "Color", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.tag", "crm_tag", "CRM Tags", "", crmTagFields),
	); err != nil {
		panic(err)
	}

	// Lost Reason
	crmLostReasonFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Description", true, false, false, "", "", "", "", nil).SetTranslate(true),
		"active":      registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.lost.reason", "crm_lost_reason", "Lost Reasons", "", crmLostReasonFields),
	); err != nil {
		panic(err)
	}
}
