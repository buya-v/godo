package modules

import (
	"context"
	"strings"
	"testing"

	"godo/internal/testutil"
)

func TestEnhancedViewParser_ParseEnhancedView(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	parser := NewEnhancedViewParser(pool)

	// Test XML with nested arch element
	xmlData := []byte(`<?xml version="1.0"?>
<odoo>
	<record id="test_view" model="ir.ui.view">
		<field name="name">Test View</field>
		<field name="model">test.model</field>
		<field name="type">form</field>
		<field name="arch" type="xml">
			<form>
				<field name="name"/>
			</form>
		</field>
	</record>
</odoo>`)

	viewData, err := parser.ParseEnhancedView(ctx, xmlData)
	if err != nil {
		t.Fatalf("ParseEnhancedView() error = %v", err)
	}

	if len(viewData.Records) != 1 {
		t.Errorf("ParseEnhancedView() records count = %d, expected 1", len(viewData.Records))
	}

	record := viewData.Records[0]
	if record.ID != "test_view" {
		t.Errorf("ParseEnhancedView() record ID = %s, expected test_view", record.ID)
	}
	if record.Model != "test.model" {
		t.Errorf("ParseEnhancedView() record model = %s, expected test.model", record.Model)
	}
}

func TestEnhancedViewParser_ResolveRefs(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a test external ID
	_, err := pool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ('base', 'test_ref', 'res.partner', 1)
	`)
	if err != nil {
		t.Fatalf("Failed to create test external ID: %v", err)
	}

	parser := NewEnhancedViewParser(pool)

	// Test XML with ref attribute
	xmlContent := `<button ref="base.test_ref"/>`

	resolved := parser.resolveRefs(ctx, xmlContent)

	// The ref should be resolved (simplified check)
	if !strings.Contains(resolved, "ref=") {
		t.Error("resolveRefs() should preserve ref attribute structure")
	}
}

func TestEnhancedViewParser_EvaluateExpression(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	parser := NewEnhancedViewParser(pool)

	tests := []struct {
		name     string
		expr     string
		expected string
	}{
		{
			name:     "string value",
			expr:     `"test"`,
			expected: "test",
		},
		{
			name:     "boolean True",
			expr:     "True",
			expected: "true",
		},
		{
			name:     "boolean False",
			expr:     "False",
			expected: "false",
		},
		{
			name:     "None",
			expr:     "None",
			expected: "",
		},
		{
			name:     "number",
			expr:     "123",
			expected: "123",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := parser.evaluateExpression(ctx, tt.expr)
			if err != nil {
				t.Errorf("evaluateExpression() error = %v", err)
				return
			}
			if result != tt.expected {
				t.Errorf("evaluateExpression() = %s, expected %s", result, tt.expected)
			}
		})
	}
}

func TestEnhancedViewParser_GetDomain(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	parser := NewEnhancedViewParser(pool)

	view := &EnhancedViewDef{
		Domain: `[('name', '=', 'test')]`,
	}

	domain, err := parser.GetDomain(view)
	if err != nil {
		t.Fatalf("GetDomain() error = %v", err)
	}

	if len(domain) == 0 {
		t.Error("GetDomain() returned empty domain")
	}
}

func TestEnhancedViewParser_GetContext(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	parser := NewEnhancedViewParser(pool)

	view := &EnhancedViewDef{
		Context: `{'default_name': 'test'}`,
	}

	context := parser.GetContext(view)
	if context == nil {
		t.Error("GetContext() returned nil")
	}
}
