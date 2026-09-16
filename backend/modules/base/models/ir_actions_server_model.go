package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irActionsServerFields := map[string]*registry.Field{
		"id":            registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":          registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"model_id":      registry.NewField("model_id", "integer", "Model ID", false, false, true, "", "", "", "", nil),
		"model_name":    registry.NewField("model_name", "char", "Model Name", false, false, true, "", "", "", "", nil),
		"state":         registry.NewField("state", "char", "State", false, false, true, "", "", "", "", nil),
		"code":          registry.NewField("code", "text", "Code", false, false, true, "", "", "", "", nil),
		"condition":     registry.NewField("condition", "text", "Condition", false, false, true, "", "", "", "", nil),
		"sequence":      registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", nil),
		"active":        registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"crud_model_id": registry.NewField("crud_model_id", "integer", "CRUD Model ID", false, false, true, "", "", "", "", nil),
		"value":         registry.NewField("value", "text", "Value", false, false, true, "", "", "", "", nil),
		"child_ids":     registry.NewField("child_ids", "text", "Child Action IDs", false, false, true, "", "", "", "", nil),
		"create_date":   registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":    registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":    registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":     registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.actions.server", "ir_actions_server", "Server Action", "", irActionsServerFields),
	); err != nil {
		panic(err)
	}
}
