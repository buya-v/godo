package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irUIMenuFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"parent_id":   registry.NewField("parent_id", "many2one", "Parent Menu", false, false, false, "ir.ui.menu", "", "", "", nil),
		"action_id":   registry.NewField("action_id", "many2one", "Action", false, false, false, "", "", "", "", nil),
		"action_type": registry.NewField("action_type", "char", "Action Type", false, false, false, "", "", "", "", nil),
		"groups_ids":  registry.NewField("groups_ids", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil),
		"sequence":    registry.NewField("sequence", "integer", "Sequence", false, false, false, "", "", "", "", nil),
		"active":      registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"created_at":  registry.NewField("created_at", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"updated_at":  registry.NewField("updated_at", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.ui.menu", "ir_ui_menu", "Menu", "", irUIMenuFields),
	); err != nil {
		panic(err)
	}
}

