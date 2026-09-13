package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irCronFields := map[string]*registry.Field{
		"id":              registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":            registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"model_id":        registry.NewField("model_id", "many2one", "Model", false, false, false, "ir.model", "", "", "", nil),
		"model_name":      registry.NewField("model_name", "char", "Model Name", false, false, false, "", "", "", "", nil),
		"code":            registry.NewField("code", "char", "Method/Action", false, false, false, "", "", "", "", nil),
		"cron_expression": registry.NewField("cron_expression", "char", "Cron Expression", false, false, false, "", "", "", "", nil),
		"interval_number": registry.NewField("interval_number", "integer", "Interval Number", false, false, false, "", "", "", "", nil),
		"interval_type":   registry.NewField("interval_type", "selection", "Interval Type", false, false, false, "", "", "", "", nil).SetSelection("minutes", "Minutes", "hours", "Hours", "days", "Days", "weeks", "Weeks", "months", "Months"),
		"numbercall":      registry.NewField("numbercall", "integer", "Number of Calls", false, false, false, "", "", "", "", nil),
		"doall":           registry.NewField("doall", "boolean", "Execute Missed", false, false, false, "", "", "", "", nil),
		"nextcall":        registry.NewField("nextcall", "datetime", "Next Execution", false, false, false, "", "", "", "", nil),
		"lastcall":        registry.NewField("lastcall", "datetime", "Last Execution", false, false, false, "", "", "", "", nil),
		"priority":        registry.NewField("priority", "integer", "Priority", false, false, false, "", "", "", "", nil),
		"user_id":         registry.NewField("user_id", "many2one", "User", false, false, false, "res.users", "", "", "", nil),
		"active":          registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		// Odoo 18 makes ir.cron a thin schedule around a linked
		// ir.actions.server, which owns name/model_id/state/code there. godo
		// keeps those on the cron row (its scheduler drives from them), but the
		// reference also stores the failure bookkeeping and the link itself, so
		// those three fields are modelled here. The delegation itself is a
		// recorded divergence, not implemented.
		"failure_count":        registry.NewField("failure_count", "integer", "Failure Count", false, false, false, "", "", "", "", nil),
		"first_failure_date":   registry.NewField("first_failure_date", "datetime", "First Failure Date", false, false, false, "", "", "", "", nil),
		"ir_actions_server_id": registry.NewField("ir_actions_server_id", "many2one", "Server Action", false, false, false, "ir.actions.server", "", "", "", nil),
		"create_date":          registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":           registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":           registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":            registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.cron", "ir_cron", "Scheduled Action", "", irCronFields),
	); err != nil {
		panic(err)
	}
}
