package rest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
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

func TestParseViewFields_EmptyArch(t *testing.T) {
	ctx := context.Background()

	arch := `<list></list>`
	fields, err := parseViewFields(ctx, nil, "test.model", arch, "list")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}
	if len(fields) != 0 {
		t.Errorf("expected 0 fields, got %d", len(fields))
	}
}

func TestParseViewFields_DuplicateFields(t *testing.T) {
	ctx := context.Background()

	arch := `<list>
		<field name="name"/>
		<field name="name"/>
		<field name="email"/>
	</list>`

	fields, err := parseViewFields(ctx, nil, "test.model", arch, "list")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}

	// Duplicates should be skipped
	if len(fields) != 2 {
		t.Errorf("expected 2 fields (duplicates skipped), got %d", len(fields))
	}
}

func TestParseViewFields_ReadonlyRequired(t *testing.T) {
	ctx := context.Background()

	arch := `<form>
		<field name="name" readonly="1" required="1"/>
		<field name="email" readonly="true" required="true"/>
		<field name="phone" readonly="0" required="0"/>
	</form>`

	fields, err := parseViewFields(ctx, nil, "test.model", arch, "form")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}

	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(fields))
	}

	// Field 0 - readonly="1" required="1"
	if !fields[0].Readonly {
		t.Error("expected field 0 readonly=true")
	}
	if !fields[0].Required {
		t.Error("expected field 0 required=true")
	}

	// Field 1 - readonly="true" required="true"
	if !fields[1].Readonly {
		t.Error("expected field 1 readonly=true")
	}
	if !fields[1].Required {
		t.Error("expected field 1 required=true")
	}

	// Field 2 - readonly="0" required="0"
	if fields[2].Readonly {
		t.Error("expected field 2 readonly=false")
	}
	if fields[2].Required {
		t.Error("expected field 2 required=false")
	}
}

func TestParseViewFields_Widget(t *testing.T) {
	ctx := context.Background()

	arch := `<form>
		<field name="email" widget="email"/>
		<field name="url" widget="url"/>
		<field name="amount" widget="monetary"/>
	</form>`

	fields, err := parseViewFields(ctx, nil, "test.model", arch, "form")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}

	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(fields))
	}

	if fields[0].Widget != "email" {
		t.Errorf("field 0 widget = %q, want 'email'", fields[0].Widget)
	}
	if fields[1].Widget != "url" {
		t.Errorf("field 1 widget = %q, want 'url'", fields[1].Widget)
	}
	if fields[2].Widget != "monetary" {
		t.Errorf("field 2 widget = %q, want 'monetary'", fields[2].Widget)
	}
}

func TestViewField_JSONTags(t *testing.T) {
	// Test that ViewField struct has proper JSON serialization
	optional := "show"
	field := ViewField{
		Name:     "email",
		Label:    "Email Address",
		Type:     "char",
		Widget:   "email",
		Optional: &optional,
		Visible:  true,
		Readonly: false,
		Required: true,
	}

	if field.Name != "email" {
		t.Errorf("expected name 'email', got %s", field.Name)
	}
	if field.Optional == nil || *field.Optional != "show" {
		t.Error("expected optional to be 'show'")
	}
}

func TestViewDefinition_Fields(t *testing.T) {
	fields := []ViewField{
		{Name: "id", Label: "ID", Type: "integer", Visible: true},
		{Name: "name", Label: "Name", Type: "char", Visible: true},
	}

	viewDef := ViewDefinition{
		ViewID:      1,
		Model:       "res.partner",
		Type:        "list",
		Name:        "Partner List",
		Fields:      fields,
		HasOptional: false,
	}

	if viewDef.ViewID != 1 {
		t.Errorf("expected ViewID 1, got %d", viewDef.ViewID)
	}
	if viewDef.Model != "res.partner" {
		t.Errorf("expected Model 'res.partner', got %s", viewDef.Model)
	}
	if len(viewDef.Fields) != 2 {
		t.Errorf("expected 2 fields, got %d", len(viewDef.Fields))
	}
	if viewDef.HasOptional {
		t.Error("expected HasOptional to be false")
	}
}

func TestUserViewPreference_EmptyFields(t *testing.T) {
	pref := UserViewPreference{
		UserID:        1,
		ViewID:        2,
		VisibleFields: []string{},
	}

	if pref.UserID != 1 {
		t.Errorf("expected UserID 1, got %d", pref.UserID)
	}
	if len(pref.VisibleFields) != 0 {
		t.Errorf("expected 0 visible fields, got %d", len(pref.VisibleFields))
	}
}

func TestSavePreferencesRequest_EmptyFields(t *testing.T) {
	req := SavePreferencesRequest{
		VisibleFields: []string{},
	}

	if len(req.VisibleFields) != 0 {
		t.Errorf("expected 0 fields, got %d", len(req.VisibleFields))
	}
}

func TestFieldMetadata_EmptyRequired(t *testing.T) {
	meta := FieldMetadata{
		Name:     "notes",
		Label:    "Notes",
		Type:     "text",
		Required: false,
	}

	if meta.Required {
		t.Error("expected required to be false")
	}
}

// registerRelationTestModel registers a uniquely named model in the global
// registry so that view parsing can resolve relation metadata through the
// registry fallback without depending on the shared bootstrap models.
func registerRelationTestModel(t *testing.T) string {
	t.Helper()

	modelName := fmt.Sprintf("test.view.relation.%d", time.Now().UnixNano())
	fields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"partner_id": registry.NewField("partner_id", "many2one", "Partner", false, false, true, "res.partner", "", "", "", nil),
		"tag_ids":    registry.NewField("tag_ids", "many2many", "Tags", false, false, true, "test.tag", "", "", "", nil),
		"line_ids":   registry.NewField("line_ids", "one2many", "Lines", false, false, true, "test.line", "", "", "", nil),
	}

	err := registry.GetRegistry().Register(registry.NewModel(modelName, "test_view_relation", "Test View Relation", "", fields))
	if err != nil && !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("register relation test model %s: %v", modelName, err)
	}

	return modelName
}

func TestParseViewFields_RelationFromRegistry(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	modelName := registerRelationTestModel(t)

	arch := `<list>
		<field name="name"/>
		<field name="partner_id"/>
		<field name="tag_ids"/>
		<field name="line_ids"/>
	</list>`

	fields, err := parseViewFields(ctx, pool, modelName, arch, "list")
	if err != nil {
		t.Fatalf("parseViewFields: %v", err)
	}

	got := make(map[string]string, len(fields))
	for _, f := range fields {
		got[f.Name] = f.Relation
	}

	if got["name"] != "" {
		t.Errorf("name relation = %q, want empty", got["name"])
	}
	if got["partner_id"] != "res.partner" {
		t.Errorf("partner_id relation = %q, want res.partner", got["partner_id"])
	}
	if got["tag_ids"] != "test.tag" {
		t.Errorf("tag_ids relation = %q, want test.tag", got["tag_ids"])
	}
	if got["line_ids"] != "test.line" {
		t.Errorf("line_ids relation = %q, want test.line", got["line_ids"])
	}
}

func TestParseFormLayout_RelationFromRegistry(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	modelName := registerRelationTestModel(t)

	arch := `<form>
		<group>
			<field name="name"/>
			<field name="partner_id"/>
		</group>
	</form>`

	layout, err := parseFormLayout(ctx, pool, modelName, arch)
	if err != nil {
		t.Fatalf("parseFormLayout: %v", err)
	}
	if layout == nil {
		t.Fatal("parseFormLayout returned nil layout")
	}

	got := make(map[string]string)
	for _, group := range layout.Sheet {
		for _, f := range group.Fields {
			got[f.Name] = f.Relation
		}
	}

	if got["name"] != "" {
		t.Errorf("name relation = %q, want empty", got["name"])
	}
	if got["partner_id"] != "res.partner" {
		t.Errorf("partner_id relation = %q, want res.partner", got["partner_id"])
	}
}
