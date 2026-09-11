package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	crmLeadFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":             registry.NewField("name", "char", "Opportunity", true, false, false, "", "", "", "", nil),
		"type":             registry.NewField("type", "selection", "Type", false, false, false, "", "", "", "", nil).SetSelection("lead", "Lead", "opportunity", "Opportunity"),
		"active":           registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"probability":      registry.NewField("probability", "float", "Probability", false, false, false, "", "", "", "", nil),
		"expected_revenue": registry.NewField("expected_revenue", "float", "Expected Revenue", false, false, false, "", "", "", "", nil),
		"date_deadline":    registry.NewField("date_deadline", "date", "Expected Closing", false, false, false, "", "", "", "", nil),
		"date_closed":      registry.NewField("date_closed", "datetime", "Closed Date", false, true, false, "", "", "", "", nil),
		"priority":         registry.NewField("priority", "selection", "Priority", false, false, false, "", "", "", "", nil),
		"stage_id":         registry.NewField("stage_id", "many2one", "Stage", false, false, false, "crm.stage", "", "", "", nil),
		"team_id":          registry.NewField("team_id", "many2one", "Sales Team", false, false, false, "crm.team", "", "", "", nil),
		"user_id":          registry.NewField("user_id", "many2one", "Salesperson", false, false, false, "res.users", "", "", "", nil),
		"partner_id":       registry.NewField("partner_id", "many2one", "Customer", false, false, false, "res.partner", "", "", "", nil),
		"company_id":       registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
		"contact_name":     registry.NewField("contact_name", "char", "Contact Name", false, false, false, "", "", "", "", nil),
		"email_from":       registry.NewField("email_from", "char", "Email", false, false, false, "", "", "", "", nil),
		"phone":            registry.NewField("phone", "char", "Phone", false, false, false, "", "", "", "", nil),
		"mobile":           registry.NewField("mobile", "char", "Mobile", false, false, false, "", "", "", "", nil),
		"street":           registry.NewField("street", "char", "Street", false, false, false, "", "", "", "", nil),
		"city":             registry.NewField("city", "char", "City", false, false, false, "", "", "", "", nil),
		"state_id":         registry.NewField("state_id", "many2one", "State", false, false, false, "res.country.state", "", "", "", nil),
		"country_id":       registry.NewField("country_id", "many2one", "Country", false, false, false, "res.country", "", "", "", nil),
		"zip":              registry.NewField("zip", "char", "Zip", false, false, false, "", "", "", "", nil),
		"website":          registry.NewField("website", "char", "Website", false, false, false, "", "", "", "", nil),
		"description":      registry.NewField("description", "text", "Notes", false, false, false, "", "", "", "", nil),
		"color":            registry.NewField("color", "integer", "Color Index", false, false, false, "", "", "", "", nil),
		"tag_ids":          registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "crm.tag", "", "", "", nil).SetRelationTable("crm_lead_tag_rel", "lead_id", "tag_id"),
		"source_id":        registry.NewField("source_id", "many2one", "Source", false, false, false, "utm.source", "", "", "", nil),
		"medium_id":        registry.NewField("medium_id", "many2one", "Medium", false, false, false, "utm.medium", "", "", "", nil),
		"campaign_id":      registry.NewField("campaign_id", "many2one", "Campaign", false, false, false, "utm.campaign", "", "", "", nil),
		"referred":         registry.NewField("referred", "char", "Referred By", false, false, false, "", "", "", "", nil),
		"date_open":        registry.NewField("date_open", "datetime", "Assigned Date", false, true, false, "", "", "", "", nil),
		"day_open":         registry.NewField("day_open", "float", "Days to Assign", false, true, false, "", "", "", "_compute_day_open", []string{"date_open", "create_date"}),
		"day_close":        registry.NewField("day_close", "float", "Days to Close", false, true, false, "", "", "", "_compute_day_close", []string{"date_closed", "create_date"}),
		// The reference names this lost_reason_id. No migration is needed: a
		// many2one is stored in <field>_id, so the column has been lost_reason_id
		// all along and only the field name was out of step -- the frontend's
		// ModelForm already maps lost_reason_id to crm.lost.reason.
		"lost_reason_id": registry.NewField("lost_reason_id", "many2one", "Lost Reason", false, false, false, "crm.lost.reason", "", "", "", nil),
		"activity_ids":   registry.NewField("activity_ids", "one2many", "Activities", false, false, false, "crm.activity,lead_id", "", "", "", nil),
		"create_date":    registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":     registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":     registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":      registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.lead", "crm_lead", "Leads/Opportunities", "", crmLeadFields),
	); err != nil {
		panic(err)
	}
}
