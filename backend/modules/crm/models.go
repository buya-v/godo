package crm

import (
	"godo/internal/orm/registry"
)

// RegisterModels registers CRM models
func RegisterModels(reg *registry.Registry) {
	// CRM Lead model
	leadFields := map[string]*registry.Field{
		"name":             registry.NewField("name", "char", "Lead Name", true, false, true, "", "", "", "", []string{}),
		"partner_id":       registry.NewField("partner_id", "many2one", "Contact", false, false, true, "res.partner", "", "", "", []string{}),
		"email":            registry.NewField("email", "char", "Email", false, false, true, "", "", "", "", []string{}),
		"phone":            registry.NewField("phone", "char", "Phone", false, false, true, "", "", "", "", []string{}),
		"stage_id":         registry.NewField("stage_id", "many2one", "Stage", false, false, true, "crm.stage", "", "", "", []string{}),
		"expected_revenue": registry.NewField("expected_revenue", "float", "Expected Revenue", false, false, true, "", "", "", "", []string{}),
		"probability":      registry.NewField("probability", "float", "Probability", false, false, true, "", "", "", "", []string{}),
		"source":           registry.NewField("source", "char", "Source", false, false, true, "", "", "", "", []string{}),
		"description":      registry.NewField("description", "text", "Description", false, false, true, "", "", "", "", []string{}),
		"user_id":          registry.NewField("user_id", "many2one", "Salesperson", false, false, true, "res.users", "", "", "", []string{}),
		"active":           registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
	}
	leadModel := registry.NewModel("crm.lead", "crm_lead", "CRM Lead", "base", leadFields)
	reg.Register(leadModel)

	// CRM Stage model
	stageFields := map[string]*registry.Field{
		"name":     registry.NewField("name", "char", "Stage Name", true, false, true, "", "", "", "", []string{}),
		"sequence": registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", []string{}),
		"fold":     registry.NewField("fold", "boolean", "Folded in Kanban", false, false, true, "", "", "", "", []string{}),
	}
	stageModel := registry.NewModel("crm.stage", "crm_stage", "CRM Stage", "base", stageFields)
	reg.Register(stageModel)

	// CRM Activity model
	activityFields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Summary", true, false, true, "", "", "", "", nil),
		"type":       registry.NewField("type", "selection", "Type", false, false, true, "", "", "", "", []string{}),
		"due_date":   registry.NewField("due_date", "date", "Due Date", false, false, true, "", "", "", "", []string{}),
		"partner_id": registry.NewField("partner_id", "many2one", "Contact", false, false, true, "res.partner", "", "", "", []string{}),
		"user_id":    registry.NewField("user_id", "many2one", "Assigned To", false, false, true, "res.users", "", "", "", nil),
		"lead_id":    registry.NewField("lead_id", "many2one", "Lead", false, false, true, "crm.lead", "", "", "", nil),
		"done":       registry.NewField("done", "boolean", "Done", false, false, true, "", "", "", "", nil),
		"note":       registry.NewField("note", "text", "Note", false, false, true, "", "", "", "", nil),
	}
	activityModel := registry.NewModel("crm.activity", "crm_activity", "CRM Activity", "base", activityFields)
	reg.Register(activityModel)
}
