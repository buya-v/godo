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
		// The column has existed since the initial schema and the user form
		// renders a Language dropdown for it, but the field was never
		// registered, so every selection a user made was silently discarded on
		// save. Registered as char to match the stored varchar column; the
		// reference makes it a non-stored selection computed from the installed
		// languages, which godo has no equivalent of.
		//
		// NOTE: storing the preference is not the same as honouring it. The
		// request language comes from the `lang` query parameter
		// (internal/api/middleware/security.go), not from the user record, so
		// this makes the choice persist and does not yet change behaviour.
		"lang": registry.NewField("lang", "char", "Language", false, false, false, "", "", "", "", nil),
		// Group membership. The relational loader already has the queries for
		// this (res_groups_users_rel, uid/gid) and the REST layer already
		// writes it, but the field was never registered, so Read could not
		// classify it as many2many and both paths were dead code.
		"groups_id":   registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetRelationTable("res_groups_users_rel", "uid", "gid"),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("res.users", "res_users", "Users", "", resUserFields),
	); err != nil {
		panic(err)
	}
}
