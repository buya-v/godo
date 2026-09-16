package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irConfigParameterFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"key":         registry.NewField("key", "char", "Key", true, false, true, "", "", "", "", nil),
		"value":       registry.NewField("value", "text", "Value", false, false, true, "", "", "", "", nil),
		"active":      registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.config_parameter", "ir_config_parameter", "System Parameter", "", irConfigParameterFields),
	); err != nil {
		panic(err)
	}
}
