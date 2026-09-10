package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irConfigParameterFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"key":         registry.NewField("key", "char", "Key", true, false, false, "", "", "", "", nil),
		"value":       registry.NewField("value", "text", "Value", false, false, false, "", "", "", "", nil),
		"active":      registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.config_parameter", "ir_config_parameter", "System Parameter", "", irConfigParameterFields),
	); err != nil {
		panic(err)
	}
}
