package models

import (
	"context"
	"fmt"

	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/orm/constraint"
)

// RegisterConstraints registers all constraints for models
func RegisterConstraints(dbPool *db.Pool, validator *constraint.Validator) error {
	// Register constraints for res.partner
	// Example: Unique email constraint
	validator.AddConstraint("res.partner", &constraint.Constraint{
		Name:    "partner_email_unique",
		Type:    constraint.TypeUnique,
		Fields:  []string{"email"},
		Message: "A partner with this email already exists",
	})

	// Example: Required name constraint (also handled by field.Required, but this provides better error messages)
	validator.AddConstraint("res.partner", &constraint.Constraint{
		Name:    "partner_name_required",
		Type:    constraint.TypeRequired,
		Fields:  []string{"name"},
		Message: "Partner name is required",
	})

	// Example: Custom check constraint - email format validation
	validator.AddConstraint("res.partner", &constraint.Constraint{
		Name:    "partner_email_format",
		Type:    constraint.TypeCheck,
		Fields:  []string{"email"},
		Message: "Invalid email format",
		CheckFunc: func(ctx context.Context, dbPool *db.Pool, values map[string]interface{}) error {
			email, ok := values["email"].(string)
			if !ok || email == "" {
				return nil // Email is optional, skip if empty
			}
			// Simple email validation
			if !isValidEmail(email) {
				return fmt.Errorf("invalid email format")
			}
			return nil
		},
	})

	// Register constraints for res.users
	// Unique login constraint
	validator.AddConstraint("res.users", &constraint.Constraint{
		Name:    "user_login_unique",
		Type:    constraint.TypeUnique,
		Fields:  []string{"login"},
		Message: "A user with this login already exists",
	})

	return nil
}

// isValidEmail performs basic email validation
func isValidEmail(email string) bool {
	if len(email) < 3 {
		return false
	}
	// Check for @ symbol
	hasAt := false
	hasDot := false
	for i, char := range email {
		if char == '@' {
			if i == 0 || i == len(email)-1 {
				return false
			}
			hasAt = true
		}
		if hasAt && char == '.' {
			if i == len(email)-1 {
				return false
			}
			hasDot = true
		}
	}
	return hasAt && hasDot
}

