package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irActionsServerFields := map[string]*registry.Field{
		"id":            registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":          registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"model_id":      registry.NewField("model_id", "integer", "Model ID", false, false, false, "", "", "", "", nil),
		"model_name":    registry.NewField("model_name", "char", "Model Name", false, false, false, "", "", "", "", nil),
		"state":         registry.NewField("state", "char", "State", false, false, false, "", "", "", "", nil),
		"code":          registry.NewField("code", "text", "Code", false, false, false, "", "", "", "", nil),
		"condition":     registry.NewField("condition", "text", "Condition", false, false, false, "", "", "", "", nil),
		"sequence":      registry.NewField("sequence", "integer", "Sequence", false, false, false, "", "", "", "", nil),
		"active":        registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"crud_model_id": registry.NewField("crud_model_id", "integer", "CRUD Model ID", false, false, false, "", "", "", "", nil),
		"value":         registry.NewField("value", "text", "Value", false, false, false, "", "", "", "", nil),
		"child_ids":     registry.NewField("child_ids", "text", "Child Action IDs", false, false, false, "", "", "", "", nil),
		"create_date":   registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":    registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":    registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":     registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.actions.server", "ir_actions_server", "Server Action", "", irActionsServerFields),
	); err != nil {
		panic(err)
	}
}
