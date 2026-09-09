package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	resUserFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"login":        registry.NewField("login", "char", "Login", true, false, false, "", "", "", "", nil),
		"email":        registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"password":     registry.NewField("password", "char", "Password", false, false, false, "", "", "", "", nil), // Will be set to default if not provided
		"company_id":   registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
		"active":       registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"is_superuser": registry.NewField("is_superuser", "boolean", "Is Superuser", false, false, false, "", "", "", "", nil),
		// Group membership. The relational loader already has the queries for
		// this (res_groups_users_rel, uid/gid) and the REST layer already
		// writes it, but the field was never registered, so Read could not
		// classify it as many2many and both paths were dead code.
		// NOTE: Odoo 18 names this field groups_id (singular). godo's own
		// readers and writers use groups_ids, so it is registered under that
		// name; reconciling with the reference is part of the version-target
		// question recorded on REF-001.
		"groups_ids": registry.NewField("groups_ids", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil),
		"created_at": registry.NewField("created_at", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"updated_at": registry.NewField("updated_at", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("res.users", "res_users", "Users", "", resUserFields),
	); err != nil {
		panic(err)
	}
}
