package models

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/orm/constraint"
)

// The registered constraints are exactly the reference's: a partner needs a
// name (but "" is one) and a login is unique. Duplicate and malformed partner
// emails are accepted, as the pinned reference accepts them.
func TestRegisterConstraintsMatchesReference(t *testing.T) {
	validator := constraint.NewValidator(nil)
	if err := RegisterConstraints(nil, validator); err != nil {
		t.Fatalf("RegisterConstraints: %v", err)
	}

	names := map[string]*constraint.Constraint{}
	for _, model := range []string{"res.partner", "res.users"} {
		for _, c := range validator.GetConstraints(model) {
			names[c.Name] = c
		}
	}
	if len(names) != 2 || names["partner_name_required"] == nil || names["user_login_unique"] == nil {
		t.Fatalf("registered constraints = %v, want partner_name_required and user_login_unique", keys(names))
	}
	if c := names["user_login_unique"]; c.Type != constraint.TypeUnique || len(c.Fields) != 1 || c.Fields[0] != "login" {
		t.Errorf("user_login_unique = %+v, want a unique constraint on login", c)
	}
}

func TestPartnerNameConstraintMatchesReference(t *testing.T) {
	validator := constraint.NewValidator(nil)
	if err := RegisterConstraints(nil, validator); err != nil {
		t.Fatalf("RegisterConstraints: %v", err)
	}
	ctx := context.Background()
	existing := int64(1)

	accepted := []map[string]interface{}{
		{"name": ""},
		{"name": "Acme", "email": "not-an-email"},
	}
	for _, values := range accepted {
		if err := validator.Validate(ctx, "res.partner", values); err != nil {
			t.Errorf("create %v refused: %v (the reference accepts it)", values, err)
		}
	}
	// A write that does not touch the name is not a missing name.
	if err := validator.ValidateWithExclude(ctx, "res.partner", map[string]interface{}{"email": "x@y.z"}, &existing); err != nil {
		t.Errorf("write without name refused: %v", err)
	}

	refused := []struct {
		label  string
		values map[string]interface{}
		write  bool
	}{
		{"create without a name", map[string]interface{}{"email": "a@b.c"}, false},
		{"create with name None", map[string]interface{}{"name": nil}, false},
		{"write clearing the name", map[string]interface{}{"name": false}, true},
	}
	for _, tt := range refused {
		var err error
		if tt.write {
			err = validator.ValidateWithExclude(ctx, "res.partner", tt.values, &existing)
		} else {
			err = validator.Validate(ctx, "res.partner", tt.values)
		}
		if err == nil || err.Error() != "Contacts require a name" {
			t.Errorf("%s: got %v, want %q", tt.label, err, "Contacts require a name")
		}
	}
}

func keys(m map[string]*constraint.Constraint) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
