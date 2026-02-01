package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irActionsUrlFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"url":        registry.NewField("url", "text", "URL", true, false, false, "", "", "", "", nil),
		"target":     registry.NewField("target", "char", "Target", false, false, false, "", "", "", "", nil),
		"active":     registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"created_at": registry.NewField("created_at", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"updated_at": registry.NewField("updated_at", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.actions.url", "ir_actions_url", "URL Action", "", irActionsUrlFields),
	); err != nil {
		panic(err)
	}
}

