package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irActionsActWindowFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"res_model":    registry.NewField("res_model", "char", "Target Model", true, false, true, "", "", "", "", nil),
		"view_mode":    registry.NewField("view_mode", "char", "View Mode", false, false, true, "", "", "", "", nil),
		"domain":       registry.NewField("domain", "text", "Domain", false, false, true, "", "", "", "", nil),
		"context":      registry.NewField("context", "text", "Context", false, false, true, "", "", "", "", nil),
		"limit":        registry.NewField("limit", "integer", "Limit", false, false, true, "", "", "", "", nil),
		"target":       registry.NewField("target", "char", "Target", false, false, true, "", "", "", "", nil),
		"auto_refresh": registry.NewField("auto_refresh", "integer", "Auto Refresh", false, false, true, "", "", "", "", nil),
		"view_ids":     registry.NewField("view_ids", "text", "View IDs", false, false, true, "", "", "", "", nil),
		"view_id":      registry.NewField("view_id", "integer", "View ID", false, false, true, "", "", "", "", nil),
		"views":        registry.NewField("views", "text", "Views", false, true, false, "", "", "", "_compute_views", []string{"view_mode", "view_id", "view_ids"}),
		"active":       registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date":  registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":   registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":   registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":    registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.actions.act_window", "ir_actions_act_window", "Window Action", "", irActionsActWindowFields),
	); err != nil {
		panic(err)
	}
}
