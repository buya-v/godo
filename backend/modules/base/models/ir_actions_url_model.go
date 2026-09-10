package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irActionsUrlFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"url":         registry.NewField("url", "text", "URL", true, false, false, "", "", "", "", nil),
		"target":      registry.NewField("target", "char", "Target", false, false, false, "", "", "", "", nil),
		"active":      registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.actions.url", "ir_actions_url", "URL Action", "", irActionsUrlFields),
	); err != nil {
		panic(err)
	}
}
