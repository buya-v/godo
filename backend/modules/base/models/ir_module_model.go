package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// Register ir.module.module model
	irModuleModuleFields := map[string]*registry.Field{
		"id":                registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":              registry.NewField("name", "char", "Technical Name", true, false, true, "", "", "", "", nil),
		"shortdesc":         registry.NewField("shortdesc", "char", "Module Name", false, false, true, "", "", "", "", nil),
		"description":       registry.NewField("description", "text", "Description", false, false, true, "", "", "", "", nil),
		"author":            registry.NewField("author", "char", "Author", false, false, true, "", "", "", "", nil),
		"website":           registry.NewField("website", "char", "Website", false, false, true, "", "", "", "", nil),
		"version":           registry.NewField("version", "char", "Version", false, false, true, "", "", "", "", nil),
		"state":             registry.NewField("state", "char", "State", false, false, true, "", "", "", "", nil),
		"installed_version": registry.NewField("installed_version", "char", "Installed Version", false, false, true, "", "", "", "", nil),
		"latest_version":    registry.NewField("latest_version", "char", "Latest Version", false, false, true, "", "", "", "", nil),
		"create_date":       registry.NewField("create_date", "datetime", "Created on", false, false, true, "", "", "", "", nil),
		"write_date":        registry.NewField("write_date", "datetime", "Last Updated on", false, false, true, "", "", "", "", nil),
		"create_uid":        registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":         registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.module.module", "ir_module_module", "Modules", "", irModuleModuleFields),
	); err != nil {
		panic(err)
	}

	// Register ir.module.dependency model
	irModuleDependencyFields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"module_id": registry.NewField("module_id", "many2one", "Module", true, false, true, "ir.module.module", "", "", "", nil),
		"name":      registry.NewField("name", "char", "Dependency Name", true, false, true, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.module.dependency", "ir_module_dependency", "Module Dependencies", "", irModuleDependencyFields),
	); err != nil {
		panic(err)
	}
}
