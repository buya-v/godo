package modules

import (
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/testutil"
)

func TestParseXPathElementsManually(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	tests := []struct {
		name         string
		childArch    string
		wantCount    int
		wantXPath    string
		wantPosition string
	}{
		{
			name: "single xpath element",
			childArch: `<xpath expr="//field[@name='name']" position="after">
				<field name="code"/>
			</xpath>`,
			wantCount:    1,
			wantXPath:    "//field[@name='name']",
			wantPosition: "after",
		},
		{
			name: "multiple xpath elements",
			childArch: `<xpath expr="//field[@name='name']" position="before">
				<field name="prefix"/>
			</xpath>
			<xpath expr="//field[@name='active']" position="replace">
				<field name="is_active"/>
			</xpath>`,
			wantCount: 2,
		},
		{
			name:      "no xpath elements",
			childArch: `<field name="name"/>`,
			wantCount: 0,
		},
		{
			name:      "empty string",
			childArch: "",
			wantCount: 0,
		},
		{
			name: "xpath without closing tag",
			childArch: `<xpath expr="//field" position="after">
				<field name="test"/>`,
			wantCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mods, err := vim.parseXPathElementsManually(tt.childArch)
			if err != nil {
				t.Fatalf("parseXPathElementsManually failed: %v", err)
			}

			if len(mods) != tt.wantCount {
				t.Errorf("expected %d modifications, got %d", tt.wantCount, len(mods))
			}

			if tt.wantCount > 0 && tt.wantXPath != "" {
				if mods[0].XPath != tt.wantXPath {
					t.Errorf("expected XPath %s, got %s", tt.wantXPath, mods[0].XPath)
				}
			}

			if tt.wantCount > 0 && tt.wantPosition != "" {
				if mods[0].Position != tt.wantPosition {
					t.Errorf("expected position %s, got %s", tt.wantPosition, mods[0].Position)
				}
			}
		})
	}
}

func TestApplyFieldModification(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	tests := []struct {
		name         string
		parentArch   string
		fieldName    string
		position     string
		content      string
		wantErr      bool
		wantContains string
	}{
		{
			name:       "after field",
			parentArch: `<form><field name="name"/><field name="active"/></form>`,
			fieldName:  "name",
			position:   "after",
			content:    `<field name="code"/>`,
			wantErr:    false,
		},
		{
			name:       "before field",
			parentArch: `<form><field name="name"/></form>`,
			fieldName:  "name",
			position:   "before",
			content:    `<field name="prefix"/>`,
			wantErr:    false,
		},
		{
			name:       "replace field",
			parentArch: `<form><field name="old_field"/></form>`,
			fieldName:  "old_field",
			position:   "replace",
			content:    `<field name="new_field"/>`,
			wantErr:    false,
		},
		{
			name:       "field not found",
			parentArch: `<form><field name="other"/></form>`,
			fieldName:  "nonexistent",
			position:   "after",
			content:    `<field name="test"/>`,
			wantErr:    true,
		},
		{
			name:       "inside field",
			parentArch: `<form><field name="partner"><tree/></field></form>`,
			fieldName:  "partner",
			position:   "inside",
			content:    `<field name="email"/>`,
			wantErr:    false,
		},
		{
			name:         "attributes position",
			parentArch:   `<form><field name="name" invisible="0"/></form>`,
			fieldName:    "name",
			position:     "attributes",
			content:      `<attribute name="invisible">1</attribute>`,
			wantErr:      false,
			wantContains: `invisible="1"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := vim.applyFieldModification(tt.parentArch, tt.fieldName, tt.position, tt.content)
			if (err != nil) != tt.wantErr {
				t.Errorf("applyFieldModification() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && result == "" {
				t.Error("expected non-empty result")
			}
			if tt.wantContains != "" && !strings.Contains(result, tt.wantContains) {
				t.Errorf("result = %s, want it to contain %s", result, tt.wantContains)
			}
			t.Logf("Result: %s", result)
		})
	}
}

func TestApplyModification(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	tests := []struct {
		name       string
		parentArch string
		mod        InheritanceModification
		wantErr    bool
	}{
		{
			name:       "valid xpath field modification",
			parentArch: `<form><field name="name"/></form>`,
			mod: InheritanceModification{
				XPath:    "//field[@name='name']",
				Position: "after",
				Content:  `<field name="code"/>`,
			},
			wantErr: false,
		},
		{
			name:       "unsupported xpath",
			parentArch: `<form><group/></form>`,
			mod: InheritanceModification{
				XPath:    "//div[contains(@class,'foo')]",
				Position: "replace",
				Content:  `<div/>`,
			},
			wantErr: true, // Unsupported complex XPath
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := vim.applyModification(tt.parentArch, tt.mod)
			if (err != nil) != tt.wantErr {
				t.Errorf("applyModification() error = %v, wantErr %v", err, tt.wantErr)
			}
			t.Logf("Result: %s, err: %v", result, err)
		})
	}
}

func TestInheritanceModificationStruct(t *testing.T) {
	t.Parallel()
	mod := InheritanceModification{
		XPath:    "//field",
		Position: "after",
		Content:  "<field name='test'/>",
	}

	if mod.XPath != "//field" {
		t.Errorf("expected XPath '//field', got '%s'", mod.XPath)
	}
	if mod.Position != "after" {
		t.Errorf("expected Position 'after', got '%s'", mod.Position)
	}
	if mod.Content != "<field name='test'/>" {
		t.Errorf("unexpected Content: %s", mod.Content)
	}
}
