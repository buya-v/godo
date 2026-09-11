package modules

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/testutil"
)

// viewParserTestCounter provides unique identifiers for test isolation
var viewParserTestCounter int64

// uniqueExternalID generates a unique external ID for test isolation
func uniqueExternalID(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&viewParserTestCounter, 1))
}

func TestEnhancedViewParser_ParseEnhancedView(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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

func TestEnhancedViewParser_ParseEnhancedView_NestedStructures(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	parser := NewEnhancedViewParser(pool)

	xmlData := []byte(`<?xml version="1.0"?>
<odoo>
	<record id="complex_form_view" model="ir.ui.view">
		<field name="arch" type="xml">
			<arch>
				<form string="Partner Form">
					<header>
						<button name="action_validate" type="object" string="Validate" class="btn-primary"/>
						<field name="state" widget="statusbar" statusbar_visible="draft,confirmed,done"/>
					</header>
					<sheet>
						<div class="oe_title">
							<h1><field name="name" placeholder="Name"/></h1>
						</div>
						<group>
							<group string="General Info">
								<field name="is_company"/>
								<field name="email"/>
								<field name="phone"/>
							</group>
							<group string="Financial Info">
								<field name="credit_limit"/>
								<field name="currency_id"/>
							</group>
						</group>
						<notebook>
							<page string="Contacts &amp; Addresses">
								<field name="child_ids">
									<tree editable="bottom">
										<field name="name"/>
										<field name="email"/>
										<field name="phone"/>
									</tree>
								</field>
							</page>
							<page string="Internal Notes">
								<field name="comment" placeholder="Internal note..."/>
							</page>
						</notebook>
					</sheet>
				</form>
			</arch>
		</field>
	</record>
</odoo>`)

	viewData, err := parser.ParseEnhancedView(ctx, xmlData)
	if err != nil {
		t.Fatalf("ParseEnhancedView() error = %v", err)
	}

	if len(viewData.Records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(viewData.Records))
	}

	record := viewData.Records[0]
	if record.ID != "complex_form_view" {
		t.Errorf("record ID = %s, want complex_form_view", record.ID)
	}

	arch := parser.GetProcessedArch(&record.View)
	if !strings.Contains(arch, "<header>") {
		t.Error("arch missing <header> element")
	}
	if !strings.Contains(arch, "<notebook>") {
		t.Error("arch missing <notebook> element")
	}
	if !strings.Contains(arch, "<tree editable=\"bottom\">") {
		t.Error("arch missing nested tree inside page")
	}
}

func TestEnhancedViewParser_ParseEnhancedView_MultipleRecords(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	parser := NewEnhancedViewParser(pool)

	xmlData := []byte(`<?xml version="1.0"?>
<odoo>
	<record id="partner_tree_view" model="ir.ui.view">
		<field name="name">res.partner.tree</field>
		<field name="arch" type="xml">
			<tree string="Partners">
				<field name="name"/>
				<field name="email"/>
			</tree>
		</field>
	</record>
	<record id="partner_form_view" model="ir.ui.view">
		<field name="name">res.partner.form</field>
		<field name="arch" type="xml">
			<form string="Partner">
				<field name="name"/>
			</form>
		</field>
	</record>
	<record id="partner_search_view" model="ir.ui.view">
		<field name="name">res.partner.search</field>
		<field name="arch" type="xml">
			<search string="Search Partners">
				<field name="name"/>
			</search>
		</field>
	</record>
</odoo>`)

	viewData, err := parser.ParseEnhancedView(ctx, xmlData)
	if err != nil {
		t.Fatalf("ParseEnhancedView() error = %v", err)
	}

	if len(viewData.Records) != 3 {
		t.Fatalf("expected 3 records, got %d", len(viewData.Records))
	}

	expectedIDs := []string{"partner_tree_view", "partner_form_view", "partner_search_view"}
	for i, expectedID := range expectedIDs {
		if viewData.Records[i].ID != expectedID {
			t.Errorf("record[%d].ID = %s, want %s", i, viewData.Records[i].ID, expectedID)
		}
	}
}

func TestEnhancedViewParser_ParseEnhancedView_InvalidXML(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	parser := NewEnhancedViewParser(pool)

	tests := []struct {
		name    string
		xmlData []byte
	}{
		{
			name:    "unclosed tag",
			xmlData: []byte(`<odoo><record id="bad_view"><field name="name">Unclosed</record></odoo>`),
		},
		{
			name:    "completely malformed",
			xmlData: []byte(`not xml at all`),
		},
		{
			name:    "mismatched root tag",
			xmlData: []byte(`<odoo><record id="v1"></record></other>`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parser.ParseEnhancedView(ctx, tt.xmlData)
			if err == nil {
				t.Errorf("ParseEnhancedView() expected error for %s, got nil", tt.name)
			}
		})
	}
}

func TestEnhancedViewParser_ParseEnhancedView_DomainValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	parser := NewEnhancedViewParser(pool)

	t.Run("valid domain attribute", func(t *testing.T) {
		xmlData := []byte(`<?xml version="1.0"?>
<odoo>
	<record id="view_with_domain" model="ir.ui.view">
		<field name="name" domain="[('state', '=', 'active')]">
			<tree><field name="name"/></tree>
		</field>
	</record>
</odoo>`)

		viewData, err := parser.ParseEnhancedView(ctx, xmlData)
		if err != nil {
			t.Fatalf("ParseEnhancedView() with valid domain unexpected error = %v", err)
		}
		if len(viewData.Records) != 1 {
			t.Fatalf("expected 1 record, got %d", len(viewData.Records))
		}
		if viewData.Records[0].View.Domain != "[('state', '=', 'active')]" {
			t.Errorf("record.View.Domain = %s, want [('state', '=', 'active')]", viewData.Records[0].View.Domain)
		}
	})

	t.Run("invalid domain attribute returns error", func(t *testing.T) {
		xmlData := []byte(`<?xml version="1.0"?>
<odoo>
	<record id="view_with_bad_domain" model="ir.ui.view">
		<field name="name" domain="not a valid domain format">
			<tree><field name="name"/></tree>
		</field>
	</record>
</odoo>`)

		_, err := parser.ParseEnhancedView(ctx, xmlData)
		if err == nil {
			t.Error("ParseEnhancedView() with bad domain should return error, got nil")
		}
		if !strings.Contains(err.Error(), "invalid domain") {
			t.Errorf("expected error to mention 'invalid domain', got: %v", err)
		}
	})
}

func TestEnhancedViewParser_ParseEnhancedView_ContextProcessing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	parser := NewEnhancedViewParser(pool)

	xmlData := []byte(`<?xml version="1.0"?>
<odoo>
	<record id="view_with_context" model="ir.ui.view">
		<field name="name" context="{'default_is_company': True, 'default_customer': 1}">
			<tree><field name="name"/></tree>
		</field>
	</record>
</odoo>`)

	viewData, err := parser.ParseEnhancedView(ctx, xmlData)
	if err != nil {
		t.Fatalf("ParseEnhancedView() error = %v", err)
	}

	if len(viewData.Records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(viewData.Records))
	}

	record := viewData.Records[0]
	if record.View.Context != "{'default_is_company': True, 'default_customer': 1}" {
		t.Errorf("record.View.Context = %s, unexpected", record.View.Context)
	}

	ctxMap := parser.GetContext(&record.View)
	if ctxMap == nil {
		t.Error("GetContext() returned nil")
	}
}

func TestEnhancedViewParser_ResolveRefs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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

	// The ref should be resolved
	if !strings.Contains(resolved, `ref="1"`) {
		t.Errorf("resolveRefs() = %q, expected to contain ref=\"1\"", resolved)
	}
}

func TestEnhancedViewParser_ResolveRefs_MultipleAndNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	ref1 := uniqueExternalID("ref_multi_1")
	ref2 := uniqueExternalID("ref_multi_2")

	_, err := pool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ('base', $1, 'ir.actions.act_window', 42),
		       ('base', $2, 'ir.actions.act_window', 99)
	`, ref1, ref2)
	if err != nil {
		t.Fatalf("Failed to insert test external IDs: %v", err)
	}

	parser := NewEnhancedViewParser(pool)

	xmlContent := fmt.Sprintf(`<form>
	<button name="btn1" ref="base.%s" string="Button 1"/>
	<button name="btn2" ref="base.%s" string="Button 2"/>
	<button name="btn3" ref="base.non_existent_ref_99999" string="Button 3"/>
	<button name="btn4" ref="invalid_no_module" string="Button 4"/>
</form>`, ref1, ref2)

	resolved := parser.resolveRefs(ctx, xmlContent)

	if !strings.Contains(resolved, `ref="42"`) {
		t.Errorf("resolveRefs() missing resolved ref 42, got:\n%s", resolved)
	}
	if !strings.Contains(resolved, `ref="99"`) {
		t.Errorf("resolveRefs() missing resolved ref 99, got:\n%s", resolved)
	}
	// Non-existent ref should be preserved
	if !strings.Contains(resolved, `ref="base.non_existent_ref_99999"`) {
		t.Errorf("resolveRefs() should preserve non-existent ref, got:\n%s", resolved)
	}
	// Invalid format ref (no dot) should be preserved
	if !strings.Contains(resolved, `ref="invalid_no_module"`) {
		t.Errorf("resolveRefs() should preserve invalid format ref, got:\n%s", resolved)
	}
}

func TestEnhancedViewParser_ResolveRef_Direct(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	parser := NewEnhancedViewParser(pool)

	refName := uniqueExternalID("direct_ref")
	_, err := pool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ('test_mod', $1, 'res.partner', 77)
	`, refName)
	if err != nil {
		t.Fatalf("Failed to create test external ID: %v", err)
	}

	t.Run("successful resolution", func(t *testing.T) {
		resID, err := parser.resolveRef(ctx, fmt.Sprintf("test_mod.%s", refName))
		if err != nil {
			t.Fatalf("resolveRef() error = %v", err)
		}
		if resID != "77" {
			t.Errorf("resolveRef() = %s, want 77", resID)
		}
	})

	t.Run("invalid format (no module prefix)", func(t *testing.T) {
		_, err := parser.resolveRef(ctx, "invalid_no_module")
		if err == nil {
			t.Error("resolveRef() expected error for invalid format, got nil")
		}
	})

	t.Run("non-existent reference", func(t *testing.T) {
		_, err := parser.resolveRef(ctx, "test_mod.does_not_exist_at_all")
		if err == nil {
			t.Error("resolveRef() expected error for non-existent ref, got nil")
		}
	})
}

func TestEnhancedViewParser_EvaluateExpression(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	parser := NewEnhancedViewParser(pool)

	tests := []struct {
		name     string
		expr     string
		expected string
	}{
		{
			name:     "string value double quotes",
			expr:     `"test"`,
			expected: "test",
		},
		{
			name:     "string value single quotes",
			expr:     `'hello world'`,
			expected: "hello world",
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
			name:     "positive number",
			expr:     "123",
			expected: "123",
		},
		{
			name:     "zero",
			expr:     "0",
			expected: "0",
		},
		{
			name:     "negative number",
			expr:     "-456",
			expected: "-456",
		},
		{
			name:     "floating point number",
			expr:     "3.1415",
			expected: "3.1415",
		},
		{
			name:     "tuple with string values",
			expr:     "('tree', 'form')",
			expected: "tree form",
		},
		{
			name:     "tuple with mixed quotes",
			expr:     `("type", '=', "customer")`,
			expected: "type = customer",
		},
		{
			name:     "python list non-domain",
			expr:     "[1, 2, 3]",
			expected: "[1 2 3]",
		},
		{
			name:     "domain expression",
			expr:     "[('state', '=', 'done')]",
			expected: "[[state = done]]",
		},
		{
			name:     "domain with boolean value",
			expr:     "[('active', '=', True)]",
			expected: "[[active = true]]",
		},
		{
			name:     "domain with numeric value",
			expr:     "[('amount', '>', 50)]",
			expected: "[[amount > 50]]",
		},
		{
			name:     "whitespace padding",
			expr:     "   True   ",
			expected: "true",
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
				t.Errorf("evaluateExpression(%q) = %q, expected %q", tt.expr, result, tt.expected)
			}
		})
	}
}

func TestEnhancedViewParser_ProcessEval(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	parser := NewEnhancedViewParser(pool)

	t.Run("eval boolean expressions in XML", func(t *testing.T) {
		input := `<form>
	<field name="is_company" eval="True"/>
	<field name="active" eval="False"/>
	<field name="comment" eval="None"/>
</form>`
		processed, err := parser.processEval(ctx, input)
		if err != nil {
			t.Fatalf("processEval() error = %v", err)
		}
		if !strings.Contains(processed, `<field name="is_company" true/>`) {
			t.Errorf("expected is_company to have true, got:\n%s", processed)
		}
		if !strings.Contains(processed, `<field name="active" false/>`) {
			t.Errorf("expected active to have false, got:\n%s", processed)
		}
	})

	t.Run("eval number and string expressions", func(t *testing.T) {
		input := `<tree>
	<field name="priority" eval="10"/>
	<field name="code" eval="'DEFAULT_CODE'"/>
</tree>`
		processed, err := parser.processEval(ctx, input)
		if err != nil {
			t.Fatalf("processEval() error = %v", err)
		}
		if !strings.Contains(processed, `<field name="priority" 10/>`) {
			t.Errorf("expected priority 10, got:\n%s", processed)
		}
		if !strings.Contains(processed, `<field name="code" DEFAULT_CODE/>`) {
			t.Errorf("expected code DEFAULT_CODE, got:\n%s", processed)
		}
	})

	t.Run("no eval attributes unchanged", func(t *testing.T) {
		input := `<form string="Test Form"><field name="name"/></form>`
		processed, err := parser.processEval(ctx, input)
		if err != nil {
			t.Fatalf("processEval() error = %v", err)
		}
		if processed != input {
			t.Errorf("processEval() modified string without eval: got %s, want %s", processed, input)
		}
	})
}

func TestEnhancedViewParser_GetProcessedArch(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	parser := NewEnhancedViewParser(pool)

	t.Run("from ArchElem", func(t *testing.T) {
		view := &EnhancedViewDef{
			ArchElem: &ArchFieldElement{
				Content: "<form><field name=\"name\"/></form>",
			},
		}
		arch := parser.GetProcessedArch(view)
		if arch != "<form><field name=\"name\"/></form>" {
			t.Errorf("GetProcessedArch() = %s, want <form><field name=\"name\"/></form>", arch)
		}
	})

	t.Run("from Arch field data", func(t *testing.T) {
		view := &EnhancedViewDef{
			Arch: &ArchField{
				Type: "xml",
				Data: "<tree><field name=\"title\"/></tree>",
			},
		}
		arch := parser.GetProcessedArch(view)
		if arch != "<tree><field name=\"title\"/></tree>" {
			t.Errorf("GetProcessedArch() = %s, want <tree><field name=\"title\"/></tree>", arch)
		}
	})

	t.Run("empty view definition", func(t *testing.T) {
		view := &EnhancedViewDef{}
		arch := parser.GetProcessedArch(view)
		if arch != "" {
			t.Errorf("GetProcessedArch() for empty view = %s, want empty string", arch)
		}
	})
}

func TestEnhancedViewParser_GetDomain(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	parser := NewEnhancedViewParser(pool)

	tests := []struct {
		name       string
		domainStr  string
		wantLen    int
		wantErr    bool
		checkFirst []interface{}
	}{
		{
			name:      "empty domain",
			domainStr: "",
			wantLen:   0,
			wantErr:   false,
		},
		{
			name:       "simple equality string",
			domainStr:  `[('name', '=', 'test')]`,
			wantLen:    1,
			wantErr:    false,
			checkFirst: []interface{}{"name", "=", "test"},
		},
		{
			name:       "multiple conditions",
			domainStr:  `[('state', '=', 'confirmed'), ('active', '=', True)]`,
			wantLen:    2,
			wantErr:    false,
			checkFirst: []interface{}{"state", "=", "confirmed"},
		},
		{
			name:       "numeric comparison",
			domainStr:  `[('amount', '>', 100)]`,
			wantLen:    1,
			wantErr:    false,
			checkFirst: []interface{}{"amount", ">", int64(100)},
		},
		{
			name:      "JSON array format",
			domainStr: `[["is_company", "=", true], ["customer", "=", 1]]`,
			wantLen:   2,
			wantErr:   false,
		},
		{
			name:      "invalid domain string format",
			domainStr: `invalid domain string`,
			wantLen:   0,
			wantErr:   true,
		},
		{
			name:      "unbalanced brackets",
			domainStr: `[('state', '=', 'open'`,
			wantLen:   0,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			view := &EnhancedViewDef{
				Domain: tt.domainStr,
			}

			var domain dom.Domain
			domain, err := parser.GetDomain(view)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetDomain() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if len(domain) != tt.wantLen {
				t.Errorf("GetDomain() length = %d, want %d", len(domain), tt.wantLen)
			}
			if len(tt.checkFirst) > 0 && len(domain) > 0 {
				if firstLeaf, ok := domain[0].([]interface{}); ok && len(firstLeaf) >= 3 {
					if firstLeaf[0] != tt.checkFirst[0] || firstLeaf[1] != tt.checkFirst[1] {
						t.Errorf("GetDomain() first leaf = %v, want prefix %v", firstLeaf, tt.checkFirst)
					}
				}
			}
		})
	}
}

func TestEnhancedViewParser_GetContext(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	parser := NewEnhancedViewParser(pool)

	tests := []struct {
		name       string
		contextStr string
	}{
		{
			name:       "empty context",
			contextStr: "",
		},
		{
			name:       "simple dictionary context",
			contextStr: `{'default_name': 'test'}`,
		},
		{
			name:       "complex dictionary context",
			contextStr: `{'default_type': 'customer', 'active_test': False, 'group_by': 'country_id'}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			view := &EnhancedViewDef{
				Context: tt.contextStr,
			}

			contextMap := parser.GetContext(view)
			if contextMap == nil {
				t.Errorf("GetContext() returned nil for %s", tt.name)
			}
		})
	}
}

func TestEnhancedViewParser_FullIntegration_NestedWithRefsAndEval(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	refAction := uniqueExternalID("act_partner")
	_, err := pool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ('base', $1, 'ir.actions.act_window', 501)
	`, refAction)
	if err != nil {
		t.Fatalf("Failed to insert test external ID: %v", err)
	}

	parser := NewEnhancedViewParser(pool)

	xmlData := []byte(fmt.Sprintf(`<?xml version="1.0"?>
<odoo>
	<record id="partner_enhanced_form" model="ir.ui.view">
		<field name="arch" type="xml" domain="[('active', '=', True)]" context="{'default_is_company': True}">
			<arch>
				<form string="Partner Integration">
					<header>
						<button name="open_action" ref="base.%s" string="Open Action" eval="True"/>
					</header>
					<sheet>
						<group>
							<field name="name"/>
							<field name="active" eval="True"/>
						</group>
					</sheet>
				</form>
			</arch>
		</field>
	</record>
</odoo>`, refAction))

	viewData, err := parser.ParseEnhancedView(ctx, xmlData)
	if err != nil {
		t.Fatalf("ParseEnhancedView() integration error = %v", err)
	}

	if len(viewData.Records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(viewData.Records))
	}

	record := viewData.Records[0]
	if record.ID != "partner_enhanced_form" {
		t.Errorf("record.ID = %s, want partner_enhanced_form", record.ID)
	}

	// Verify domain parsing
	domVal, err := parser.GetDomain(&record.View)
	if err != nil {
		t.Errorf("GetDomain() error = %v", err)
	}
	if len(domVal) == 0 {
		t.Error("GetDomain() returned empty domain")
	}

	// Verify context parsing
	ctxMap := parser.GetContext(&record.View)
	if ctxMap == nil {
		t.Error("GetContext() returned nil")
	}

	// Verify arch content has resolved ref (501) and eval (true)
	arch := parser.GetProcessedArch(&record.View)
	if !strings.Contains(arch, `ref="501"`) {
		t.Errorf("expected arch to contain resolved ref='501', got:\n%s", arch)
	}
	if !strings.Contains(arch, `true`) {
		t.Errorf("expected arch to contain evaluated expression 'true', got:\n%s", arch)
	}
}

func TestEnhancedViewParser_DataTagWrapper(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	parser := NewEnhancedViewParser(pool)

	t.Run("odoo data wrapper", func(t *testing.T) {
		xmlData := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<odoo>
	<data noupdate="1">
		<record id="wrapped_view_1" model="ir.ui.view">
			<field name="name">Wrapped View 1</field>
			<field name="model">res.partner</field>
			<field name="type">form</field>
			<field name="arch" type="xml">
				<form string="Partner 1"><field name="name"/></form>
			</field>
		</record>
		<record id="wrapped_view_2" model="ir.ui.view">
			<field name="name">Wrapped View 2</field>
			<field name="model">res.partner</field>
			<field name="type">list</field>
			<field name="arch" type="xml">
				<list string="Partners 2"><field name="name"/></list>
			</field>
		</record>
	</data>
</odoo>`)

		viewData, err := parser.ParseEnhancedView(ctx, xmlData)
		if err != nil {
			t.Fatalf("ParseEnhancedView() error = %v", err)
		}
		if len(viewData.Records) != 2 {
			t.Fatalf("expected 2 records, got %d", len(viewData.Records))
		}
		if viewData.Records[0].ID != "wrapped_view_1" || viewData.Records[0].View.Name != "Wrapped View 1" {
			t.Errorf("record 0 mismatch: %+v", viewData.Records[0])
		}
		if viewData.Records[1].ID != "wrapped_view_2" || viewData.Records[1].View.Name != "Wrapped View 2" {
			t.Errorf("record 1 mismatch: %+v", viewData.Records[1])
		}
	})

	t.Run("data root wrapper", func(t *testing.T) {
		xmlData := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<data>
	<record id="data_root_view" model="ir.ui.view">
		<field name="name">Data Root View</field>
		<field name="model">res.company</field>
		<field name="type">form</field>
		<field name="arch" type="xml">
			<form string="Company"><field name="name"/></form>
		</field>
	</record>
</data>`)

		viewData, err := parser.ParseEnhancedView(ctx, xmlData)
		if err != nil {
			t.Fatalf("ParseEnhancedView() error = %v", err)
		}
		if len(viewData.Records) != 1 {
			t.Fatalf("expected 1 record, got %d", len(viewData.Records))
		}
		if viewData.Records[0].ID != "data_root_view" || viewData.Records[0].View.Name != "Data Root View" {
			t.Errorf("record mismatch: %+v", viewData.Records[0])
		}
	})
}

func TestEnhancedViewParser_MultipleFieldElements(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	refParent := uniqueExternalID("parent_view")
	_, err := pool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ('base', $1, 'ir.ui.view', 888)
	`, refParent)
	if err != nil {
		t.Fatalf("Failed to insert test external ID: %v", err)
	}

	parser := NewEnhancedViewParser(pool)

	xmlData := []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<odoo>
	<record id="full_partner_form" model="ir.ui.view">
		<field name="name">res.partner.form.custom</field>
		<field name="model">res.partner</field>
		<field name="type">form</field>
		<field name="priority" eval="20"/>
		<field name="inherit_id" ref="base.%s"/>
		<field name="domain">[('is_company', '=', True)]</field>
		<field name="context">{'default_is_company': True, 'group_by': ['country_id']}</field>
		<field name="arch" type="xml">
			<form string="Custom Partner">
				<sheet>
					<field name="name"/>
					<field name="email"/>
				</sheet>
			</form>
		</field>
	</record>
</odoo>`, refParent))

	viewData, err := parser.ParseEnhancedView(ctx, xmlData)
	if err != nil {
		t.Fatalf("ParseEnhancedView() error = %v", err)
	}
	if len(viewData.Records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(viewData.Records))
	}

	rec := viewData.Records[0]
	if rec.ID != "full_partner_form" {
		t.Errorf("rec.ID = %s, want full_partner_form", rec.ID)
	}
	if rec.View.Name != "res.partner.form.custom" {
		t.Errorf("rec.View.Name = %s, want res.partner.form.custom", rec.View.Name)
	}
	if rec.View.Model != "res.partner" {
		t.Errorf("rec.View.Model = %s, want res.partner", rec.View.Model)
	}
	if rec.View.Type != "form" {
		t.Errorf("rec.View.Type = %s, want form", rec.View.Type)
	}
	if rec.View.Priority != 20 {
		t.Errorf("rec.View.Priority = %d, want 20", rec.View.Priority)
	}
	if rec.View.Inherit != fmt.Sprintf("base.%s", refParent) {
		t.Errorf("rec.View.Inherit = %s, want base.%s", rec.View.Inherit, refParent)
	}
	if rec.View.Domain != "[('is_company', '=', True)]" {
		t.Errorf("rec.View.Domain = %s, want [('is_company', '=', True)]", rec.View.Domain)
	}

	// Test GetContext
	ctxMap := parser.GetContext(&rec.View)
	if ctxMap["default_is_company"] != true {
		t.Errorf("expected default_is_company true, got %v", ctxMap["default_is_company"])
	}
	if groups, ok := ctxMap["group_by"].([]interface{}); !ok || len(groups) != 1 || groups[0] != "country_id" {
		t.Errorf("expected group_by ['country_id'], got %v", ctxMap["group_by"])
	}

	// Test GetDomain
	domain, err := parser.GetDomain(&rec.View)
	if err != nil || len(domain) != 1 {
		t.Fatalf("GetDomain() failed or wrong length: %v, len=%d", err, len(domain))
	}

	// Test GetProcessedArch
	arch := parser.GetProcessedArch(&rec.View)
	if !strings.Contains(arch, "<form string=\"Custom Partner\">") {
		t.Errorf("processed arch missing form tag, got:\n%s", arch)
	}
}

func TestEnhancedViewParser_ContextAdvanced(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	parser := NewEnhancedViewParser(pool)

	tests := []struct {
		name       string
		contextStr string
		verify     func(t *testing.T, res map[string]interface{})
	}{
		{
			name:       "nested dictionaries and lists",
			contextStr: `{'default_parent_id': 1, 'nested': {'flag': True, 'count': 42}, 'tags': ['urgent', 'vip']}`,
			verify: func(t *testing.T, res map[string]interface{}) {
				if res["default_parent_id"] != int64(1) && res["default_parent_id"] != float64(1) {
					t.Errorf("default_parent_id = %v", res["default_parent_id"])
				}
				nested, ok := res["nested"].(map[string]interface{})
				if !ok {
					t.Fatalf("nested is not map: %v", res["nested"])
				}
				if nested["flag"] != true {
					t.Errorf("nested.flag = %v", nested["flag"])
				}
				tags, ok := res["tags"].([]interface{})
				if !ok || len(tags) != 2 {
					t.Fatalf("tags is not []interface{} of len 2: %v", res["tags"])
				}
				if tags[0] != "urgent" || tags[1] != "vip" {
					t.Errorf("tags = %v", tags)
				}
			},
		},
		{
			name:       "numbers booleans and none",
			contextStr: `{'active_test': False, 'rate': 3.14, 'offset': -5, 'note': None}`,
			verify: func(t *testing.T, res map[string]interface{}) {
				if res["active_test"] != false {
					t.Errorf("active_test = %v", res["active_test"])
				}
				if res["rate"] != 3.14 {
					t.Errorf("rate = %v", res["rate"])
				}
				if res["offset"] != int64(-5) && res["offset"] != float64(-5) {
					t.Errorf("offset = %v", res["offset"])
				}
				if res["note"] != nil {
					t.Errorf("note = %v", res["note"])
				}
			},
		},
		{
			name:       "escaped quotes in strings",
			contextStr: `{'title': 'O\'Reilly', "desc": "Double \"quote\""}`,
			verify: func(t *testing.T, res map[string]interface{}) {
				if res["title"] != "O'Reilly" {
					t.Errorf("title = %q, want O'Reilly", res["title"])
				}
				if res["desc"] != "Double \"quote\"" {
					t.Errorf("desc = %q, want Double \"quote\"", res["desc"])
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			view := &EnhancedViewDef{Context: tt.contextStr}
			ctxMap := parser.GetContext(view)
			if ctxMap == nil {
				t.Fatalf("GetContext() returned nil")
			}
			tt.verify(t, ctxMap)
		})
	}
}

func TestEnhancedViewParser_EvalExpressionsAdvanced(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	refTarget := uniqueExternalID("eval_ref_act")
	_, err := pool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ('base', $1, 'ir.actions.act_window', 777)
	`, refTarget)
	if err != nil {
		t.Fatalf("Failed to insert test external ID: %v", err)
	}

	parser := NewEnhancedViewParser(pool)

	t.Run("arithmetic in evaluateExpression", func(t *testing.T) {
		res, err := parser.evaluateExpression(ctx, "10 + 20")
		if err != nil || res != "30" {
			t.Errorf("evaluateExpression('10 + 20') = %s, %v, want 30", res, err)
		}

		res, err = parser.evaluateExpression(ctx, "50 - 15")
		if err != nil || res != "35" {
			t.Errorf("evaluateExpression('50 - 15') = %s, %v, want 35", res, err)
		}
	})

	t.Run("ref call in expression", func(t *testing.T) {
		expr := fmt.Sprintf("ref('base.%s')", refTarget)
		res, err := parser.evaluateExpression(ctx, expr)
		if err != nil || res != "777" {
			t.Errorf("evaluateExpression(%s) = %s, %v, want 777", expr, res, err)
		}
	})

	t.Run("single quote eval and ref in XML", func(t *testing.T) {
		input := fmt.Sprintf(`<form><button ref='base.%s' eval='True'/></form>`, refTarget)
		resolved := parser.resolveRefs(ctx, input)
		if !strings.Contains(resolved, `ref='777'`) {
			t.Errorf("resolveRefs with single quote failed: %s", resolved)
		}

		processed, err := parser.processEval(ctx, resolved)
		if err != nil || !strings.Contains(processed, `true`) {
			t.Errorf("processEval with single quote failed: %s, %v", processed, err)
		}
	})
}
