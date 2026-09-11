package models

import (
	"context"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	resUserFields := map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"login": registry.NewField("login", "char", "Login", true, false, false, "", "", "", "", nil),
		"email": registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		// The reference declares password copy=False, so copying a user must
		// not carry the source's credential and the copy cannot authenticate
		// with it.
		"password":     registry.NewField("password", "char", "Password", false, false, false, "", "", "", "", nil).SetCopy(false),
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
	resUsers := registry.NewModel("res.users", "res_users", "Users", "", resUserFields)
	resUsers.SetCopyData(resUsersCopyData)
	if err := registry.GetRegistry().Register(resUsers); err != nil {
		panic(err)
	}
	// password is a non-stored computed field in the reference: it is never
	// part of a copy (copy=False) and it always reads as "" when no credential
	// was set, so the reference creates a passwordless user without an error.
	// godo stores it in a plain column, so a create that omits it must still
	// write the empty credential the reference exposes; otherwise the INSERT
	// hits the column's NOT NULL constraint.
	operations.RegisterCreateDefaults("res.users", defaultUserPassword)
	// res.users.company_id defaults to env.company in the reference, so a new
	// user form arrives with the current company already selected. The column
	// has no PostgreSQL default, so the JSON-RPC onchange first_call needs the
	// model hook to answer it instead of False.
	operations.RegisterModelDefaults("res.users", resUsersDefaults)
}

// resUsersDefaults mirrors the res.users _default_* methods godo's schema can
// stand in for. Only company_id has a reachable stand-in: env.company, or
// godo's single company when the request carries no company context.
func resUsersDefaults(ctx context.Context, dbPool *db.Pool, requested []string) map[string]interface{} {
	for _, name := range requested {
		if name == "company_id" {
			if companyID := operations.CurrentCompanyID(ctx, dbPool); companyID > 0 {
				return map[string]interface{}{"company_id": companyID}
			}
			break
		}
	}
	return nil
}

// defaultUserPassword gives a user created without a password the empty
// credential the reference's _compute_password produces, instead of leaving
// the NOT NULL column unset.
func defaultUserPassword(_ context.Context, _ *db.Pool, _ *registry.Registry, values map[string]interface{}) error {
	if _, provided := values["password"]; !provided {
		values["password"] = ""
	}
	return nil
}

// resUsersCopyData mirrors res.users.copy_data in the reference: a copy gets
// the login "<login> (copy)" and the name "<name> (copy)". The login rename is
// what keeps the copy from colliding with its source's unique login; the name
// rename matches the reference's displayed copy name. As there, an explicit
// copy default wins (this runs before the defaults are merged), and the name is
// left alone when the caller supplies a partner_id, because the reference's
// name comes from its partner.
func resUsersCopyData(values, defaults map[string]interface{}) {
	if _, overridden := defaults["name"]; !overridden {
		if _, partnerOverridden := defaults["partner_id"]; !partnerOverridden {
			appendCopySuffix(values, "name")
		}
	}
	if _, overridden := defaults["login"]; !overridden {
		appendCopySuffix(values, "login")
	}
}

func appendCopySuffix(values map[string]interface{}, field string) {
	if text, ok := values[field].(string); ok {
		values[field] = text + " (copy)"
	}
}
