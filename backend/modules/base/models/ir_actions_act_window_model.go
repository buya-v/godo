package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irActionsActWindowFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"res_model":    registry.NewField("res_model", "char", "Target Model", true, false, false, "", "", "", "", nil),
		"view_mode":    registry.NewField("view_mode", "char", "View Mode", false, false, false, "", "", "", "", nil),
		"domain":       registry.NewField("domain", "text", "Domain", false, false, false, "", "", "", "", nil),
		"context":      registry.NewField("context", "text", "Context", false, false, false, "", "", "", "", nil),
		"limit":        registry.NewField("limit", "integer", "Limit", false, false, false, "", "", "", "", nil),
		"target":       registry.NewField("target", "char", "Target", false, false, false, "", "", "", "", nil),
		"auto_refresh": registry.NewField("auto_refresh", "integer", "Auto Refresh", false, false, false, "", "", "", "", nil),
		"view_ids":     registry.NewField("view_ids", "text", "View IDs", false, false, false, "", "", "", "", nil),
		"view_id":      registry.NewField("view_id", "integer", "View ID", false, false, false, "", "", "", "", nil),
		"views":        registry.NewField("views", "text", "Views", false, true, false, "", "", "", "_compute_views", []string{"view_mode", "view_id", "view_ids"}),
		"active":       registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date":  registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":   registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":   registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":    registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.actions.act_window", "ir_actions_act_window", "Window Action", "", irActionsActWindowFields),
	); err != nil {
		panic(err)
	}
}
