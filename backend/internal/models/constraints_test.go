package models

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/orm/constraint"
)

func TestIsValidEmail(t *testing.T) {
	tests := []struct {
		name     string
		email    string
		expected bool
	}{
		{"valid email", "test@example.com", true},
		{"valid with subdomain", "user@mail.example.com", true},
		{"valid with plus", "user+tag@example.com", true},
		{"valid minimal", "a@b.c", true},

		{"empty string", "", false},
		{"too short", "a@", false},
		{"no at symbol", "testexample.com", false},
		{"at at start", "@example.com", false},
		{"at at end", "test@", false},
		{"no domain", "test@com", false},
		{"dot at end", "test@example.", false},
		{"just at", "@", false},
		{"just dot", ".", false},
		{"two chars", "a@", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidEmail(tt.email)
			if result != tt.expected {
				t.Errorf("isValidEmail(%q) = %v, want %v", tt.email, result, tt.expected)
			}
		})
	}
}

func TestRegisterConstraints(t *testing.T) {
	// Create a validator without database (nil pool)
	validator := constraint.NewValidator(nil)

	// Register constraints
	err := RegisterConstraints(nil, validator)
	if err != nil {
		t.Fatalf("RegisterConstraints failed: %v", err)
	}

	// Verify constraints were registered for res.partner
	partnerConstraints := validator.GetConstraints("res.partner")
	if len(partnerConstraints) == 0 {
		t.Error("expected constraints for res.partner")
	}

	// Check for specific constraints
	hasEmailUnique := false
	hasNameRequired := false
	hasEmailFormat := false
	for _, c := range partnerConstraints {
		switch c.Name {
		case "partner_email_unique":
			hasEmailUnique = true
			if c.Type != constraint.TypeUnique {
				t.Errorf("partner_email_unique type = %v, want TypeUnique", c.Type)
			}
		case "partner_name_required":
			hasNameRequired = true
			if c.Type != constraint.TypeRequired {
				t.Errorf("partner_name_required type = %v, want TypeRequired", c.Type)
			}
		case "partner_email_format":
			hasEmailFormat = true
			if c.Type != constraint.TypeCheck {
				t.Errorf("partner_email_format type = %v, want TypeCheck", c.Type)
			}
		}
	}

	if !hasEmailUnique {
		t.Error("missing partner_email_unique constraint")
	}
	if !hasNameRequired {
		t.Error("missing partner_name_required constraint")
	}
	if !hasEmailFormat {
		t.Error("missing partner_email_format constraint")
	}

	// Verify constraints were registered for res.users
	userConstraints := validator.GetConstraints("res.users")
	if len(userConstraints) == 0 {
		t.Error("expected constraints for res.users")
	}

	hasLoginUnique := false
	for _, c := range userConstraints {
		if c.Name == "user_login_unique" {
			hasLoginUnique = true
			if c.Type != constraint.TypeUnique {
				t.Errorf("user_login_unique type = %v, want TypeUnique", c.Type)
			}
		}
	}

	if !hasLoginUnique {
		t.Error("missing user_login_unique constraint")
	}
}

func TestRegisterConstraints_NoErrors(t *testing.T) {
	// Create validator without db
	validator := constraint.NewValidator(nil)

	// Should not error
	err := RegisterConstraints(nil, validator)
	if err != nil {
		t.Errorf("RegisterConstraints should not error: %v", err)
	}
}

func TestConstraintFields(t *testing.T) {
	validator := constraint.NewValidator(nil)
	RegisterConstraints(nil, validator)

	// Check partner_email_unique has correct fields
	partnerConstraints := validator.GetConstraints("res.partner")
	for _, c := range partnerConstraints {
		if c.Name == "partner_email_unique" {
			if len(c.Fields) != 1 || c.Fields[0] != "email" {
				t.Errorf("partner_email_unique fields = %v, want [email]", c.Fields)
			}
		}
		if c.Name == "partner_name_required" {
			if len(c.Fields) != 1 || c.Fields[0] != "name" {
				t.Errorf("partner_name_required fields = %v, want [name]", c.Fields)
			}
		}
	}

	// Check user_login_unique has correct fields
	userConstraints := validator.GetConstraints("res.users")
	for _, c := range userConstraints {
		if c.Name == "user_login_unique" {
			if len(c.Fields) != 1 || c.Fields[0] != "login" {
				t.Errorf("user_login_unique fields = %v, want [login]", c.Fields)
			}
		}
	}
}

func TestEmailFormatCheckFunc(t *testing.T) {
	t.Parallel()
	validator := constraint.NewValidator(nil)
	RegisterConstraints(nil, validator)

	// Find the email format constraint
	var checkFunc func(ctx context.Context, dbPool interface{}, values map[string]interface{}) error
	for _, c := range validator.GetConstraints("res.partner") {
		if c.Name == "partner_email_format" && c.CheckFunc != nil {
			checkFunc = func(ctx context.Context, dbPool interface{}, values map[string]interface{}) error {
				return c.CheckFunc(ctx, nil, values)
			}
			break
		}
	}
	if checkFunc == nil {
		t.Fatal("Could not find partner_email_format CheckFunc")
	}

	ctx := context.Background()

	// Valid email should not error
	err := checkFunc(ctx, nil, map[string]interface{}{"email": "test@example.com"})
	if err != nil {
		t.Errorf("Expected no error for valid email, got: %v", err)
	}

	// Invalid email should error
	err = checkFunc(ctx, nil, map[string]interface{}{"email": "not-an-email"})
	if err == nil {
		t.Error("Expected error for invalid email")
	}

	// Empty email should not error (optional)
	err = checkFunc(ctx, nil, map[string]interface{}{"email": ""})
	if err != nil {
		t.Errorf("Expected no error for empty email, got: %v", err)
	}

	// Missing email should not error (optional)
	err = checkFunc(ctx, nil, map[string]interface{}{"name": "Test"})
	if err != nil {
		t.Errorf("Expected no error for missing email field, got: %v", err)
	}
}

func TestConstraintMessages(t *testing.T) {
	validator := constraint.NewValidator(nil)
	RegisterConstraints(nil, validator)

	partnerConstraints := validator.GetConstraints("res.partner")
	for _, c := range partnerConstraints {
		if c.Message == "" {
			t.Errorf("constraint %s has empty message", c.Name)
		}
	}
}
