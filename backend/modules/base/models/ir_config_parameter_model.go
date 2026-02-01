package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irConfigParameterFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"key":        registry.NewField("key", "char", "Key", true, false, false, "", "", "", "", nil),
		"value":      registry.NewField("value", "text", "Value", false, false, false, "", "", "", "", nil),
		"active":     registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"created_at": registry.NewField("created_at", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"updated_at": registry.NewField("updated_at", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.config_parameter", "ir_config_parameter", "System Parameter", "", irConfigParameterFields),
	); err != nil {
		panic(err)
	}
}
