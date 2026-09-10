package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// Register ir.module.module model
	irModuleModuleFields := map[string]*registry.Field{
		"id":                registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":              registry.NewField("name", "char", "Technical Name", true, false, false, "", "", "", "", nil),
		"shortdesc":         registry.NewField("shortdesc", "char", "Module Name", false, false, false, "", "", "", "", nil),
		"description":       registry.NewField("description", "text", "Description", false, false, false, "", "", "", "", nil),
		"author":            registry.NewField("author", "char", "Author", false, false, false, "", "", "", "", nil),
		"website":           registry.NewField("website", "char", "Website", false, false, false, "", "", "", "", nil),
		"version":           registry.NewField("version", "char", "Version", false, false, false, "", "", "", "", nil),
		"state":             registry.NewField("state", "char", "State", false, false, false, "", "", "", "", nil),
		"installed_version": registry.NewField("installed_version", "char", "Installed Version", false, false, false, "", "", "", "", nil),
		"latest_version":    registry.NewField("latest_version", "char", "Latest Version", false, false, false, "", "", "", "", nil),
		"create_date":       registry.NewField("create_date", "datetime", "Created At", false, false, true, "", "", "", "", nil),
		"write_date":        registry.NewField("write_date", "datetime", "Updated At", false, false, true, "", "", "", "", nil),
		"create_uid":        registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":         registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.module.module", "ir_module_module", "Modules", "", irModuleModuleFields),
	); err != nil {
		panic(err)
	}

	// Register ir.module.dependency model
	irModuleDependencyFields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"module_id": registry.NewField("module_id", "many2one", "Module", true, false, false, "ir.module.module", "", "", "", nil),
		"name":      registry.NewField("name", "char", "Dependency Name", true, false, false, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.module.dependency", "ir_module_dependency", "Module Dependencies", "", irModuleDependencyFields),
	); err != nil {
		panic(err)
	}
}
