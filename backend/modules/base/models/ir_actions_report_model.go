package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irActionsReportFields := map[string]*registry.Field{
		"id":                registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":              registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"model":             registry.NewField("model", "char", "Model", true, false, true, "", "", "", "", nil),
		"report_type":       registry.NewField("report_type", "selection", "Report Type", false, false, true, "", "", "", "", nil),
		"report_name":       registry.NewField("report_name", "char", "Report Name", false, false, true, "", "", "", "", nil),
		"template":          registry.NewField("template", "text", "Template", false, false, true, "", "", "", "", nil),
		"print_report_name": registry.NewField("print_report_name", "char", "Printed Report Name", false, false, true, "", "", "", "", nil),
		"multi":             registry.NewField("multi", "boolean", "Multi Record", false, false, true, "", "", "", "", nil),
		"attachment":        registry.NewField("attachment", "char", "Attachment", false, false, true, "", "", "", "", nil),
		"binding_model":     registry.NewField("binding_model", "char", "Binding Model", false, false, true, "", "", "", "", nil),
		"binding_type":      registry.NewField("binding_type", "selection", "Binding Type", false, false, true, "", "", "", "", nil),
		"groups_id":         registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetRelationTable("ir_actions_report_groups_rel", "report_id", "group_id"),
		"active":            registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date":       registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":        registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":        registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":         registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.actions.report", "ir_actions_report", "Report Action", "", irActionsReportFields),
	); err != nil {
		panic(err)
	}
}
