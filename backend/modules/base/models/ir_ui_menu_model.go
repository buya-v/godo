package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irUIMenuFields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":      registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"parent_id": registry.NewField("parent_id", "many2one", "Parent Menu", false, false, false, "ir.ui.menu", "", "", "", nil),
		// Odoo 18 models the menu's action as a single `reference` field
		// holding "<model>,<id>", replacing godo's action_id/action_type pair.
		"action":      registry.NewField("action", "reference", "Action", false, false, false, "", "", "", "", nil),
		"groups_id":   registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetArrayStored(),
		"sequence":    registry.NewField("sequence", "integer", "Sequence", false, false, false, "", "", "", "", nil),
		"active":      registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.ui.menu", "ir_ui_menu", "Menu", "", irUIMenuFields),
	); err != nil {
		panic(err)
	}
}
