package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// Register res.groups model
	resGroupsFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		// The column has existed since the initial schema and the Groups admin
		// page requests and renders it, but the field was never registered, so
		// the value was dropped from every response and the column showed empty.
		// Text, matching the reference.
		"comment":     registry.NewField("comment", "text", "Comment", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("res.groups", "res_groups", "User Groups", "", resGroupsFields),
	); err != nil {
		panic(err)
	}

	// Register ir.model.fields.access model
	irModelFieldsAccessFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"model_id":    registry.NewField("model_id", "many2one", "Model", true, false, false, "ir.model", "", "", "", nil),
		"field_name":  registry.NewField("field_name", "char", "Field Name", true, false, false, "", "", "", "", nil),
		"group_id":    registry.NewField("group_id", "many2one", "Group", false, false, false, "res.groups", "", "", "", nil),
		"perm_read":   registry.NewField("perm_read", "boolean", "Read Permission", false, false, false, "", "", "", "", nil),
		"perm_write":  registry.NewField("perm_write", "boolean", "Write Permission", false, false, false, "", "", "", "", nil),
		"perm_create": registry.NewField("perm_create", "boolean", "Create Permission", false, false, false, "", "", "", "", nil),
		"active":      registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.model.fields.access", "ir_model_fields_access", "Field Access Rights", "", irModelFieldsAccessFields),
	); err != nil {
		panic(err)
	}

	// Register ir.model.access model
	irModelAccessFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"model_id":    registry.NewField("model_id", "many2one", "Model", true, false, false, "ir.model", "", "", "", nil),
		"group_id":    registry.NewField("group_id", "many2one", "Group", false, false, false, "res.groups", "", "", "", nil),
		"perm_read":   registry.NewField("perm_read", "boolean", "Read Permission", false, false, false, "", "", "", "", nil),
		"perm_write":  registry.NewField("perm_write", "boolean", "Write Permission", false, false, false, "", "", "", "", nil),
		"perm_create": registry.NewField("perm_create", "boolean", "Create Permission", false, false, false, "", "", "", "", nil),
		"perm_unlink": registry.NewField("perm_unlink", "boolean", "Delete Permission", false, false, false, "", "", "", "", nil),
		"active":      registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.model.access", "ir_model_access", "Access Rights", "", irModelAccessFields),
	); err != nil {
		panic(err)
	}

	// Register ir.rule model
	irRuleFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"model_id":     registry.NewField("model_id", "many2one", "Model", true, false, false, "ir.model", "", "", "", nil),
		"domain_force": registry.NewField("domain_force", "text", "Domain", false, false, false, "", "", "", "", nil),
		"groups":       registry.NewField("groups", "text", "Groups", false, false, false, "", "", "", "", nil),
		"active":       registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"global":       registry.NewField("global", "boolean", "Global", false, false, false, "", "", "", "", nil),
		"create_date":  registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":   registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":   registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":    registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.rule", "ir_rule", "Record Rules", "", irRuleFields),
	); err != nil {
		panic(err)
	}
}
