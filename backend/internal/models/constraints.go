package models

import (
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/constraint"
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
