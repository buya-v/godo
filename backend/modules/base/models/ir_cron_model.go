package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irCronFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"model_id":   registry.NewField("model_id", "many2one", "Model", false, false, true, "ir.model", "", "", "", nil),
		"model_name": registry.NewField("model_name", "char", "Model Name", false, false, true, "", "", "", "", nil),
		"code":       registry.NewField("code", "char", "Method/Action", false, false, true, "", "", "", "", nil),
		// cron_expression and numbercall are deliberate godo extensions with no
		// reference counterpart, recorded by TECH-003c. The pinned Odoo 18
		// ir.cron schedules only through interval_number/interval_type and has
		// no bounded-run count, so neither behaviour can be expressed there:
		// cron_expression drives the scheduler's cron-syntax path
		// (calculateNextCall/rescheduleLater) and numbercall limits how many
		// times a job runs before it deactivates. (doall was dropped by the
		// same slice: the scheduler read it into its struct but never branched
		// on it, so it was inert.)
		"cron_expression": registry.NewField("cron_expression", "char", "Cron Expression", false, false, true, "", "", "", "", nil),
		"interval_number": registry.NewField("interval_number", "integer", "Interval Number", false, false, true, "", "", "", "", nil),
		"interval_type":   registry.NewField("interval_type", "selection", "Interval Type", false, false, true, "", "", "", "", nil).SetSelection("minutes", "Minutes", "hours", "Hours", "days", "Days", "weeks", "Weeks", "months", "Months"),
		"numbercall":      registry.NewField("numbercall", "integer", "Number of Calls", false, false, true, "", "", "", "", nil),
		"nextcall":        registry.NewField("nextcall", "datetime", "Next Execution", false, false, true, "", "", "", "", nil),
		"lastcall":        registry.NewField("lastcall", "datetime", "Last Execution", false, false, true, "", "", "", "", nil),
		"priority":        registry.NewField("priority", "integer", "Priority", false, false, true, "", "", "", "", nil),
		"user_id":         registry.NewField("user_id", "many2one", "User", false, false, true, "res.users", "", "", "", nil),
		"active":          registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		// Odoo 18 makes ir.cron a thin schedule around a linked
		// ir.actions.server, which owns name/model_id/state/code there. godo
		// keeps those on the cron row (its scheduler drives from them), but the
		// reference also stores the failure bookkeeping and the link itself, so
		// those three fields are modelled here. The delegation itself is a
		// recorded divergence, not implemented.
		"failure_count":        registry.NewField("failure_count", "integer", "Failure Count", false, false, true, "", "", "", "", nil),
		"first_failure_date":   registry.NewField("first_failure_date", "datetime", "First Failure Date", false, false, true, "", "", "", "", nil),
		"ir_actions_server_id": registry.NewField("ir_actions_server_id", "many2one", "Server Action", false, false, true, "ir.actions.server", "", "", "", nil),
		"create_date":          registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":           registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":           registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":            registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.cron", "ir_cron", "Scheduled Action", "", irCronFields),
	); err != nil {
		panic(err)
	}
}
