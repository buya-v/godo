package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	crmLeadFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":             registry.NewField("name", "char", "Opportunity", true, false, true, "", "", "", "", nil),
		"type":             registry.NewField("type", "selection", "Type", false, false, true, "", "", "", "", nil).SetSelection("lead", "Lead", "opportunity", "Opportunity"),
		"active":           registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"probability":      registry.NewField("probability", "float", "Probability", false, false, true, "", "", "", "", nil),
		"expected_revenue": registry.NewField("expected_revenue", "float", "Expected Revenue", false, false, true, "", "", "", "", nil),
		"date_deadline":    registry.NewField("date_deadline", "date", "Expected Closing", false, false, true, "", "", "", "", nil),
		"date_closed":      registry.NewField("date_closed", "datetime", "Closed Date", false, true, true, "", "", "", "", nil),
		"priority": registry.NewField("priority", "selection", "Priority", false, false, true, "", "", "", "", nil).
			SetSelection("0", "Low", "1", "Medium", "2", "High", "3", "Very High"),
		"stage_id":         registry.NewField("stage_id", "many2one", "Stage", false, false, true, "crm.stage", "", "", "", nil),
		"team_id":          registry.NewField("team_id", "many2one", "Sales Team", false, false, true, "crm.team", "", "", "", nil),
		"user_id":          registry.NewField("user_id", "many2one", "Salesperson", false, false, true, "res.users", "", "", "", nil),
		"partner_id":       registry.NewField("partner_id", "many2one", "Customer", false, false, true, "res.partner", "", "", "", nil),
		"company_id":       registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", nil),
		"contact_name":     registry.NewField("contact_name", "char", "Contact Name", false, false, true, "", "", "", "", nil),
		"email_from":       registry.NewField("email_from", "char", "Email", false, false, true, "", "", "", "", nil),
		"phone":            registry.NewField("phone", "char", "Phone", false, false, true, "", "", "", "", nil),
		"mobile":           registry.NewField("mobile", "char", "Mobile", false, false, true, "", "", "", "", nil),
		"street":           registry.NewField("street", "char", "Street", false, false, true, "", "", "", "", nil),
		"city":             registry.NewField("city", "char", "City", false, false, true, "", "", "", "", nil),
		"state_id":         registry.NewField("state_id", "many2one", "State", false, false, true, "res.country.state", "", "", "", nil),
		"country_id":       registry.NewField("country_id", "many2one", "Country", false, false, true, "res.country", "", "", "", nil),
		"zip":              registry.NewField("zip", "char", "Zip", false, false, true, "", "", "", "", nil),
		"website":          registry.NewField("website", "char", "Website", false, false, true, "", "", "", "", nil),
		"description":      registry.NewField("description", "text", "Notes", false, false, true, "", "", "", "", nil),
		"color":            registry.NewField("color", "integer", "Color Index", false, false, true, "", "", "", "", nil),
		"tag_ids":          registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "crm.tag", "", "", "", nil).SetRelationTable("crm_lead_tag_rel", "lead_id", "tag_id"),
		"source_id":        registry.NewField("source_id", "many2one", "Source", false, false, true, "utm.source", "", "", "", nil),
		"medium_id":        registry.NewField("medium_id", "many2one", "Medium", false, false, true, "utm.medium", "", "", "", nil),
		"campaign_id":      registry.NewField("campaign_id", "many2one", "Campaign", false, false, true, "utm.campaign", "", "", "", nil),
		"referred":         registry.NewField("referred", "char", "Referred By", false, false, true, "", "", "", "", nil),
		"date_open":        registry.NewField("date_open", "datetime", "Assigned Date", false, true, true, "", "", "", "", nil),
		"day_open":         registry.NewField("day_open", "float", "Days to Assign", false, true, false, "", "", "", "_compute_day_open", []string{"date_open", "create_date"}),
		"day_close":        registry.NewField("day_close", "float", "Days to Close", false, true, false, "", "", "", "_compute_day_close", []string{"date_closed", "create_date"}),
		// The reference names this lost_reason_id. No migration is needed: a
		// many2one is stored in <field>_id, so the column has been lost_reason_id
		// all along and only the field name was out of step -- the frontend's
		// ModelForm already maps lost_reason_id to crm.lost.reason.
		"lost_reason_id": registry.NewField("lost_reason_id", "many2one", "Lost Reason", false, false, true, "crm.lost.reason", "", "", "", nil),
		"activity_ids":   registry.NewField("activity_ids", "one2many", "Activities", false, false, false, "crm.activity,lead_id", "", "", "", nil),
		"create_date":    registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":     registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":     registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":      registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.lead", "crm_lead", "Leads/Opportunities", "", crmLeadFields),
	); err != nil {
		panic(err)
	}
}
