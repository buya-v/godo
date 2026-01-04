package rest

import (
	"context"
	"testing"
)

func TestFormatFieldLabel(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"expected_revenue", "Expected Revenue"},
		{"name", "Name"},
		{"user_id", "User Id"},
		{"contact_name", "Contact Name"},
		{"email_from", "Email From"},
		{"", ""},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			result := formatFieldLabel(test.input)
			if result != test.expected {
				t.Errorf("formatFieldLabel(%q) = %q, want %q", test.input, result, test.expected)
			}
		})
	}
}

func TestApplyVisibility(t *testing.T) {
	showOptional := "show"
	hideOptional := "hide"

	tests := []struct {
		name      string
		fields    []ViewField
		userPrefs *UserViewPreference
		expected  []bool // expected visibility for each field
	}{
		{
			name: "no optional fields - all visible",
			fields: []ViewField{
				{Name: "name", Optional: nil},
				{Name: "email", Optional: nil},
			},
			userPrefs: nil,
			expected:  []bool{true, true},
		},
		{
			name: "optional show - visible by default",
			fields: []ViewField{
				{Name: "name", Optional: nil},
				{Name: "email", Optional: &showOptional},
			},
			userPrefs: nil,
			expected:  []bool{true, true},
		},
		{
			name: "optional hide - hidden by default",
			fields: []ViewField{
				{Name: "name", Optional: nil},
				{Name: "phone", Optional: &hideOptional},
			},
			userPrefs: nil,
			expected:  []bool{true, false},
		},
		{
			name: "user preference overrides default",
			fields: []ViewField{
				{Name: "name", Optional: nil},
				{Name: "email", Optional: &showOptional},
				{Name: "phone", Optional: &hideOptional},
			},
			userPrefs: &UserViewPreference{
				VisibleFields: []string{"phone"}, // Only phone selected as visible
			},
			expected: []bool{true, false, true}, // name always visible, email hidden (not in prefs), phone visible (in prefs)
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			applyVisibility(test.fields, test.userPrefs)

			for i, field := range test.fields {
				if field.Visible != test.expected[i] {
					t.Errorf("field %q visibility = %v, want %v", field.Name, field.Visible, test.expected[i])
				}
			}
		})
	}
}

func TestParseViewFields(t *testing.T) {
	ctx := context.Background()

	arch := `<list string="Test List">
		<field name="name"/>
		<field name="email" optional="show"/>
		<field name="phone" optional="hide"/>
		<field name="address" string="Street Address"/>
	</list>`

	fields, err := parseViewFields(ctx, nil, "test.model", arch, "list")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}

	if len(fields) != 4 {
		t.Errorf("expected 4 fields, got %d", len(fields))
	}

	// Check field 0 - name (not optional)
	if fields[0].Name != "name" {
		t.Errorf("field 0 name = %q, want 'name'", fields[0].Name)
	}
	if fields[0].Optional != nil {
		t.Errorf("field 0 optional = %v, want nil", fields[0].Optional)
	}

	// Check field 1 - email (optional show)
	if fields[1].Name != "email" {
		t.Errorf("field 1 name = %q, want 'email'", fields[1].Name)
	}
	if fields[1].Optional == nil || *fields[1].Optional != "show" {
		t.Errorf("field 1 optional = %v, want 'show'", fields[1].Optional)
	}

	// Check field 2 - phone (optional hide)
	if fields[2].Name != "phone" {
		t.Errorf("field 2 name = %q, want 'phone'", fields[2].Name)
	}
	if fields[2].Optional == nil || *fields[2].Optional != "hide" {
		t.Errorf("field 2 optional = %v, want 'hide'", fields[2].Optional)
	}

	// Check field 3 - address (with string label override)
	if fields[3].Name != "address" {
		t.Errorf("field 3 name = %q, want 'address'", fields[3].Name)
	}
	if fields[3].Label != "Street Address" {
		t.Errorf("field 3 label = %q, want 'Street Address'", fields[3].Label)
	}
}
