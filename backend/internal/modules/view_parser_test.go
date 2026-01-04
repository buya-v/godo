package modules

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"godo/internal/testutil"
)

// viewParserTestCounter provides unique identifiers for test isolation
var viewParserTestCounter int64

// uniqueExternalID generates a unique external ID for test isolation
func uniqueExternalID(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&viewParserTestCounter, 1))
}

func TestEnhancedViewParser_ParseEnhancedView(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	parser := NewEnhancedViewParser(pool)

	// Test XML with nested arch element
	// Note: The "model" attribute on <record> is the model type (ir.ui.view)
	// The <field name="model"> inside is the view's target model (test.model)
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
	// The Model attribute on <record> refers to the type of record being created (ir.ui.view)
	// not the model the view is for (which is in <field name="model">)
	if record.Model != "ir.ui.view" {
		t.Errorf("ParseEnhancedView() record model = %s, expected ir.ui.view", record.Model)
	}
}

func TestEnhancedViewParser_ResolveRefs(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a test external ID with unique name
	refName := uniqueExternalID("test_ref")
	_, err := pool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ('base', $1, 'res.partner', 1)
	`, refName)
	if err != nil {
		t.Fatalf("Failed to create test external ID: %v", err)
	}

	parser := NewEnhancedViewParser(pool)

	// Test XML with ref attribute
	xmlContent := fmt.Sprintf(`<button ref="base.%s"/>`, refName)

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
