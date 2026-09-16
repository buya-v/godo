package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// Activity Type
	crmActivityTypeFields := map[string]*registry.Field{
		"id":              registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":            registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil).SetTranslate(true),
		"summary":         registry.NewField("summary", "char", "Default Summary", false, false, true, "", "", "", "", nil).SetTranslate(true),
		"sequence":        registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", nil),
		"active":          registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"delay_count":     registry.NewField("delay_count", "integer", "Schedule Delay", false, false, true, "", "", "", "", nil),
		"delay_unit":      registry.NewField("delay_unit", "selection", "Delay Unit", false, false, true, "", "", "", "", nil),
		"icon":            registry.NewField("icon", "char", "Icon", false, false, true, "", "", "", "", nil),
		"decoration_type": registry.NewField("decoration_type", "selection", "Decoration Type", false, false, true, "", "", "", "", nil),
		"category":        registry.NewField("category", "selection", "Action Type", false, false, true, "", "", "", "", nil),
		"create_date":     registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":      registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":      registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":       registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.activity.type", "crm_activity_type", "Activity Types", "", crmActivityTypeFields),
	); err != nil {
		panic(err)
	}

	// Activity
	crmActivityFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"summary":          registry.NewField("summary", "char", "Summary", false, false, true, "", "", "", "", nil),
		"note":             registry.NewField("note", "text", "Note", false, false, true, "", "", "", "", nil),
		"date_deadline":    registry.NewField("date_deadline", "date", "Due Date", true, false, true, "", "", "", "", nil),
		"activity_type_id": registry.NewField("activity_type_id", "many2one", "Activity Type", true, false, true, "crm.activity.type", "", "", "", nil),
		"lead_id":          registry.NewField("lead_id", "many2one", "Lead/Opportunity", false, false, true, "crm.lead", "", "", "", nil),
		"user_id":          registry.NewField("user_id", "many2one", "Assigned To", true, false, true, "res.users", "", "", "", nil),
		"state":            registry.NewField("state", "selection", "State", false, true, false, "", "", "", "_compute_state", []string{"date_deadline"}),
		"done":             registry.NewField("done", "boolean", "Done", false, false, true, "", "", "", "", nil),
		"date_done":        registry.NewField("date_done", "datetime", "Completed Date", false, true, true, "", "", "", "", nil),
		"feedback":         registry.NewField("feedback", "text", "Feedback", false, false, true, "", "", "", "", nil),
		"create_date":      registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":       registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":       registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":        registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.activity", "crm_activity", "Activities", "", crmActivityFields),
	); err != nil {
		panic(err)
	}
}
