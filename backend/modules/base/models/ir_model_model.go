package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// Register ir.model model
	irModelFields := map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Model Name", true, false, false, "", "", "", "", nil),
		"model": registry.NewField("model", "char", "Model Technical Name", true, false, false, "", "", "", "", nil),
		"state": registry.NewField("state", "char", "State", false, false, false, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.model", "ir_model", "Models", "", irModelFields),
	); err != nil {
		panic(err)
	}

	// Register ir.model.fields model
	irModelAccessFields := map[string]*registry.Field{
		"id":                registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":              registry.NewField("name", "char", "Field Name", true, false, false, "", "", "", "", nil),
		"model_id":          registry.NewField("model_id", "many2one", "Model", true, false, false, "ir.model", "", "", "", nil),
		"field_description": registry.NewField("field_description", "char", "Field Description", false, false, false, "", "", "", "", nil),
		"ttype":             registry.NewField("ttype", "char", "Field Type", true, false, false, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.model.fields", "ir_model_fields", "Model Fields", "", irModelAccessFields),
	); err != nil {
		panic(err)
	}
}
