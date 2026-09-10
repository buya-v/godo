package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// Activity Type
	crmActivityTypeFields := map[string]*registry.Field{
		"id":              registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":            registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil).SetTranslate(true),
		"summary":         registry.NewField("summary", "char", "Default Summary", false, false, false, "", "", "", "", nil).SetTranslate(true),
		"sequence":        registry.NewField("sequence", "integer", "Sequence", false, false, false, "", "", "", "", nil),
		"active":          registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"delay_count":     registry.NewField("delay_count", "integer", "Schedule Delay", false, false, false, "", "", "", "", nil),
		"delay_unit":      registry.NewField("delay_unit", "selection", "Delay Unit", false, false, false, "", "", "", "", nil),
		"icon":            registry.NewField("icon", "char", "Icon", false, false, false, "", "", "", "", nil),
		"decoration_type": registry.NewField("decoration_type", "selection", "Decoration Type", false, false, false, "", "", "", "", nil),
		"category":        registry.NewField("category", "selection", "Action Type", false, false, false, "", "", "", "", nil),
		"create_date":     registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":      registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":      registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":       registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.activity.type", "crm_activity_type", "Activity Types", "", crmActivityTypeFields),
	); err != nil {
		panic(err)
	}

	// Activity
	crmActivityFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"summary":          registry.NewField("summary", "char", "Summary", false, false, false, "", "", "", "", nil),
		"note":             registry.NewField("note", "text", "Note", false, false, false, "", "", "", "", nil),
		"date_deadline":    registry.NewField("date_deadline", "date", "Due Date", true, false, false, "", "", "", "", nil),
		"activity_type_id": registry.NewField("activity_type_id", "many2one", "Activity Type", true, false, false, "crm.activity.type", "", "", "", nil),
		"lead_id":          registry.NewField("lead_id", "many2one", "Lead/Opportunity", false, false, false, "crm.lead", "", "", "", nil),
		"user_id":          registry.NewField("user_id", "many2one", "Assigned To", true, false, false, "res.users", "", "", "", nil),
		"state":            registry.NewField("state", "selection", "State", false, true, false, "", "", "_compute_state", "date_deadline", []string{"date_deadline"}),
		"done":             registry.NewField("done", "boolean", "Done", false, false, false, "", "", "", "", nil),
		"date_done":        registry.NewField("date_done", "datetime", "Completed Date", false, true, false, "", "", "", "", nil),
		"feedback":         registry.NewField("feedback", "text", "Feedback", false, false, false, "", "", "", "", nil),
		"create_date":      registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":       registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":       registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":        registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.activity", "crm_activity", "Activities", "", crmActivityFields),
	); err != nil {
		panic(err)
	}
}
