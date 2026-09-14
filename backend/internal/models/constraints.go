package models

import (
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/constraint"
	"github.com/buya-v/godo/internal/orm/registry"
)

// RegisterConstraints registers the model constraints the reference enforces.
//
// Only rules the pinned Odoo 18 reference has belong here. Checked live: it
// accepts two partners with the same email, an email that is not an address,
// and a partner named "" -- so the unique-email and email-format constraints
// godo carried as examples are gone -- but refuses a partner with no name
// ("Contacts require a name", the check_name SQL constraint, which tests for
// NULL) and a second user with the same login.
func RegisterConstraints(dbPool *db.Pool, validator *constraint.Validator) error {
	validator.AddConstraint("res.partner", &constraint.Constraint{
		Name:       "partner_name_required",
		Type:       constraint.TypeRequired,
		Fields:     []string{"name"},
		AllowEmpty: true,
		Message:    "Contacts require a name",
	})

	validator.AddConstraint("res.users", &constraint.Constraint{
		Name:    "user_login_unique",
		Type:    constraint.TypeUnique,
		Fields:  []string{"login"},
		Message: "You can not have two users with the same login!",
	})

	return nil
}

// RegisterSQLConstraintMessages records, on the registry, the message Odoo
// raises when one of the model constraints above is enforced by PostgreSQL
// instead of in Python. The JSON-RPC envelope consults these by the database
// constraint's name to answer a unique or check violation with the reference's
// text. The two entries are the constraints the reference has as
// _sql_constraints (res_users._sql_constraints login_key and
// res_partner._check_name).
func RegisterSQLConstraintMessages(reg *registry.Registry) {
	if reg == nil {
		return
	}
	reg.RegisterSQLConstraintMessage("res_users_login_key", "You can not have two users with the same login!")
	reg.RegisterSQLConstraintMessage("res_partner_check_name", "Contacts require a name")
}
