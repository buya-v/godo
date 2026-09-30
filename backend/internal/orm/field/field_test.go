package field

import (
	"testing"
)

func TestNew(t *testing.T) {
	f := New("name", TypeChar)

	if f.Name != "name" {
		t.Errorf("expected name 'name', got '%s'", f.Name)
	}
	if f.Type != TypeChar {
		t.Errorf("expected type TypeChar, got '%s'", f.Type)
	}
	if f.Required {
		t.Error("expected Required to be false by default")
	}
	if f.Readonly {
		t.Error("expected Readonly to be false by default")
	}
	if !f.Store {
		t.Error("expected Store to be true by default")
	}
	if f.Context == nil {
		t.Error("expected Context to be initialized")
	}
}

func TestWithDescription(t *testing.T) {
	f := New("name", TypeChar).WithDescription("Test Description")

	if f.Description != "Test Description" {
		t.Errorf("expected description 'Test Description', got '%s'", f.Description)
	}
}

func TestSetRequired(t *testing.T) {
	f := New("name", TypeChar).SetRequired()

	if !f.Required {
		t.Error("expected Required to be true")
	}
}

func TestSetReadonly(t *testing.T) {
	f := New("name", TypeChar).SetReadonly()

	if !f.Readonly {
		t.Error("expected Readonly to be true")
	}
}

func TestNotStored(t *testing.T) {
	f := New("name", TypeChar).NotStored()

	if f.Store {
		t.Error("expected Store to be false")
	}
}

func TestWithDefault(t *testing.T) {
	f := New("active", TypeBoolean).WithDefault(true)

	if f.Default != true {
		t.Errorf("expected default true, got %v", f.Default)
	}
}

func TestWithIndex(t *testing.T) {
	f := New("name", TypeChar).WithIndex("btree")

	if f.Index != "btree" {
		t.Errorf("expected index 'btree', got '%s'", f.Index)
	}
}

func TestWithHelp(t *testing.T) {
	f := New("name", TypeChar).WithHelp("Enter your name")

	if f.Help != "Enter your name" {
		t.Errorf("expected help 'Enter your name', got '%s'", f.Help)
	}
}

func TestWithRelation(t *testing.T) {
	f := New("partner_id", TypeMany2one).WithRelation("res.partner")

	if f.Relation != "res.partner" {
		t.Errorf("expected relation 'res.partner', got '%s'", f.Relation)
	}
}

func TestWithInverse(t *testing.T) {
	f := New("line_ids", TypeOne2many).WithInverse("order_id")

	if f.Inverse != "order_id" {
		t.Errorf("expected inverse 'order_id', got '%s'", f.Inverse)
	}
}

func TestWithInverseField(t *testing.T) {
	f := New("line_ids", TypeOne2many).WithInverseField("order_id")

	if f.Inverse != "order_id" {
		t.Errorf("expected inverse 'order_id', got '%s'", f.Inverse)
	}
}

func TestWithSelection(t *testing.T) {
	options := []SelectionItem{
		{Value: "draft", Label: "Draft"},
		{Value: "done", Label: "Done"},
	}
	f := New("state", TypeSelection).WithSelection(options)

	if len(f.Selection) != 2 {
		t.Errorf("expected 2 selection options, got %d", len(f.Selection))
	}
	if f.Selection[0].Value != "draft" {
		t.Errorf("expected first option value 'draft', got '%s'", f.Selection[0].Value)
	}
}

func TestComputed(t *testing.T) {
	f := New("total", TypeFloat).Computed("_compute_total", "price", "quantity")

	if f.Compute != "_compute_total" {
		t.Errorf("expected compute '_compute_total', got '%s'", f.Compute)
	}
	if len(f.Depends) != 2 {
		t.Errorf("expected 2 depends, got %d", len(f.Depends))
	}
	if f.Store {
		t.Error("expected Store to be false for computed field")
	}
}

func TestStoredComputed(t *testing.T) {
	f := New("total", TypeFloat).StoredComputed("_compute_total", "price", "quantity")

	if f.Compute != "_compute_total" {
		t.Errorf("expected compute '_compute_total', got '%s'", f.Compute)
	}
	if len(f.Depends) != 2 {
		t.Errorf("expected 2 depends, got %d", len(f.Depends))
	}
	if !f.Store {
		t.Error("expected Store to be true for stored computed field")
	}
}

func TestTranslated(t *testing.T) {
	f := New("name", TypeChar).Translated()

	if !f.Translate {
		t.Error("expected Translate to be true")
	}
}

func TestSetCompanyDependent(t *testing.T) {
	f := New("price", TypeFloat).SetOrganisationDependent()

	if !f.OrganisationDependent {
		t.Error("expected CompanyDependent to be true")
	}
}

func TestRelated(t *testing.T) {
	f := New("user_email", TypeChar).Related("user_id.email")

	if f.Type != TypeRelated {
		t.Errorf("expected type TypeRelated, got %v", f.Type)
	}
	if f.Relation != "user_id.email" {
		t.Errorf("expected relation 'user_id.email', got '%s'", f.Relation)
	}
	if f.Store {
		t.Error("expected Store to be false for related field by default")
	}
}

func TestStoredRelated(t *testing.T) {
	f := New("user_email", TypeChar).StoredRelated("user_id.email")

	if f.Type != TypeRelated {
		t.Errorf("expected type TypeRelated, got %v", f.Type)
	}
	if f.Relation != "user_id.email" {
		t.Errorf("expected relation 'user_id.email', got '%s'", f.Relation)
	}
	if !f.Store {
		t.Error("expected Store to be true for stored related field")
	}
}

func TestSetTransient(t *testing.T) {
	f := New("wizard_field", TypeChar).SetTransient()

	if f.Type != TypeTransient {
		t.Errorf("expected type TypeTransient, got %v", f.Type)
	}
	if f.Store {
		t.Error("expected Store to be false for transient field")
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		field   *Field
		wantErr bool
	}{
		{
			name:    "valid char field",
			field:   New("name", TypeChar),
			wantErr: false,
		},
		{
			name:    "empty name",
			field:   &Field{Type: TypeChar},
			wantErr: true,
		},
		{
			name:    "empty type",
			field:   &Field{Name: "test"},
			wantErr: true,
		},
		{
			name:    "many2one without relation",
			field:   New("partner_id", TypeMany2one),
			wantErr: true,
		},
		{
			name:    "many2one with relation",
			field:   New("partner_id", TypeMany2one).WithRelation("res.partner"),
			wantErr: false,
		},
		{
			name:    "one2many without relation",
			field:   New("line_ids", TypeOne2many),
			wantErr: true,
		},
		{
			name:    "many2many without relation",
			field:   New("tag_ids", TypeMany2many),
			wantErr: true,
		},
		{
			name:    "related without relation",
			field:   New("partner_name", TypeRelated),
			wantErr: true,
		},
		{
			name:    "related with relation",
			field:   New("partner_name", TypeRelated).WithRelation("partner_id.name"),
			wantErr: false,
		},
		{
			name:    "transient field valid",
			field:   New("temp_field", TypeTransient),
			wantErr: false,
		},
		{
			name:    "selection without options",
			field:   New("state", TypeSelection),
			wantErr: true,
		},
		{
			name: "selection with options",
			field: New("state", TypeSelection).WithSelection([]SelectionItem{
				{Value: "draft", Label: "Draft"},
			}),
			wantErr: false,
		},
		{
			name:    "computed without depends",
			field:   &Field{Name: "total", Type: TypeFloat, Compute: "_compute_total", Depends: []string{}},
			wantErr: true,
		},
		{
			name:    "computed with depends",
			field:   New("total", TypeFloat).Computed("_compute_total", "price"),
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.field.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetSQLType(t *testing.T) {
	tests := []struct {
		fieldType Type
		expected  string
	}{
		{TypeChar, "VARCHAR(255)"},
		{TypeText, "TEXT"},
		{TypeInteger, "INTEGER"},
		{TypeFloat, "NUMERIC"},
		{TypeBoolean, "BOOLEAN"},
		{TypeDate, "DATE"},
		{TypeDateTime, "TIMESTAMP"},
		{TypeBinary, "BYTEA"},
		{TypeSelection, "VARCHAR(255)"},
		{TypeMany2one, "INTEGER"},
		{TypeHTML, "TEXT"},
		{TypeJSON, "JSONB"},
		{TypeMonetary, "NUMERIC"},
		{TypeReference, "VARCHAR(255)"},
		{TypeRelated, "VARCHAR(255)"},
		{TypeTransient, "TEXT"},
		{"unknown", "TEXT"}, // Default case
	}

	for _, tt := range tests {
		t.Run(string(tt.fieldType), func(t *testing.T) {
			f := New("test", tt.fieldType)
			sqlType := f.GetSQLType()
			if sqlType != tt.expected {
				t.Errorf("GetSQLType() = %s, expected %s", sqlType, tt.expected)
			}
		})
	}
}

func TestGetSQLTypeCompanyDependent(t *testing.T) {
	f := New("note", TypeChar).SetOrganisationDependent()
	if got := f.GetSQLType(); got != "JSONB" {
		t.Errorf("GetSQLType() for company-dependent char = %s, expected JSONB", got)
	}
}

func TestChainedMethods(t *testing.T) {
	f := New("price", TypeFloat).
		WithDescription("Product Price").
		SetRequired().
		WithDefault(0.0).
		WithHelp("Enter the product price").
		WithIndex("btree")

	if f.Name != "price" {
		t.Errorf("expected name 'price', got '%s'", f.Name)
	}
	if f.Description != "Product Price" {
		t.Errorf("expected description 'Product Price', got '%s'", f.Description)
	}
	if !f.Required {
		t.Error("expected Required to be true")
	}
	if f.Default != 0.0 {
		t.Errorf("expected default 0.0, got %v", f.Default)
	}
	if f.Help != "Enter the product price" {
		t.Errorf("expected help text, got '%s'", f.Help)
	}
	if f.Index != "btree" {
		t.Errorf("expected index 'btree', got '%s'", f.Index)
	}
}

func TestTypeConstants(t *testing.T) {
	// Test that all type constants are defined
	types := []Type{
		TypeChar, TypeText, TypeInteger, TypeFloat, TypeBoolean,
		TypeDate, TypeDateTime, TypeBinary, TypeSelection,
		TypeMany2one, TypeOne2many, TypeMany2many,
		TypeHTML, TypeJSON, TypeMonetary, TypeRelated, TypeFunction,
		TypeReference, TypeTransient,
	}

	for _, typ := range types {
		if typ == "" {
			t.Errorf("type constant should not be empty")
		}
	}
}
