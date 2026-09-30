package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	crmTeamFields := map[string]*registry.Field{
		"id":              registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":            registry.NewField("name", "char", "Team Name", true, false, true, "", "", "", "", nil).SetTranslate(true),
		"sequence":        registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", nil),
		"active":          registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"company_id":      registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", nil),
		"user_id":         registry.NewField("user_id", "many2one", "Team Leader", false, false, true, "res.users", "", "", "", nil),
		"member_ids":      registry.NewField("member_ids", "many2many", "Team Members", false, false, false, "res.users", "", "", "", nil).SetRelationTable("crm_team_member_rel", "team_id", "user_id"),
		"color":           registry.NewField("color", "integer", "Color Index", false, false, true, "", "", "", "", nil),
		"alias_email":     registry.NewField("alias_email", "char", "Email Alias", false, false, true, "", "", "", "", nil),
		"invoiced_target": registry.NewField("invoiced_target", "float", "Invoicing Target", false, false, true, "", "", "", "", nil),
		"create_date":     registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":      registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":      registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":       registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.team", "crm_team", "Sales Teams", "", crmTeamFields),
	); err != nil {
		panic(err)
	}
}
