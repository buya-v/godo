package modules

import (
	"context"
	"strings"
	"testing"

	"godo/internal/db"
	"godo/internal/testutil"
)

func TestViewInheritanceManager_ResolveInheritance(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	vim := NewViewInheritanceManager(pool)

	// Create base view
	baseViewID := createTestView(t, pool, ctx, "res.partner", "form", `
		<form>
			<sheet>
				<group>
					<field name="name"/>
					<field name="email"/>
				</group>
			</sheet>
		</form>
	`, nil, "base", "view_partner_form")

	// Create inherited view that adds a field
	_ = createTestView(t, pool, ctx, "res.partner", "form", `
		<xpath expr="//field[@name='name']" position="after">
			<field name="phone"/>
		</xpath>
	`, &baseViewID, "custom", "view_partner_form_inherit")

	// Resolve inheritance
	err := vim.ResolveInheritance(ctx)
	if err != nil {
		t.Fatalf("Failed to resolve inheritance: %v", err)
	}

	// Verify merged view contains the new field
	var mergedArch string
	err = pool.QueryRow(ctx, `
		SELECT arch FROM ir_ui_view WHERE id = $1
	`, baseViewID).Scan(&mergedArch)
	if err != nil {
		t.Fatalf("Failed to query merged view: %v", err)
	}

	// Check that phone field was added after name field
	if !containsField(mergedArch, "phone") {
		t.Error("Merged view should contain 'phone' field")
	}

	// Verify name field comes before phone field
	nameIndex := findFieldIndex(mergedArch, "name")
	phoneIndex := findFieldIndex(mergedArch, "phone")
	if nameIndex == -1 || phoneIndex == -1 {
		t.Error("Both name and phone fields should exist in merged view")
	}
	if nameIndex >= phoneIndex {
		t.Error("Name field should come before phone field in merged view")
	}
}

func TestViewInheritanceManager_MergeView_Replace(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	vim := NewViewInheritanceManager(pool)

	parentArch := `
		<form>
			<field name="name"/>
			<field name="email"/>
		</form>
	`

	childArch := `
		<xpath expr="//field[@name='email']" position="replace">
			<field name="email" required="1"/>
		</xpath>
	`

	merged, err := vim.mergeView(parentArch, childArch, 1)
	if err != nil {
		t.Fatalf("Failed to merge view: %v", err)
	}

	// Check that email field was replaced with required version
	if !containsString(merged, `required="1"`) {
		t.Error("Merged view should contain required attribute")
	}

	// Check that name field still exists
	if !containsField(merged, "name") {
		t.Error("Merged view should still contain name field")
	}
}

func TestViewInheritanceManager_MergeView_Inside(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	vim := NewViewInheritanceManager(pool)

	parentArch := `
		<form>
			<field name="name"/>
		</form>
	`

	childArch := `
		<xpath expr="//field[@name='name']" position="inside">
			<field name="email"/>
		</xpath>
	`

	merged, err := vim.mergeView(parentArch, childArch, 1)
	if err != nil {
		t.Fatalf("Failed to merge view: %v", err)
	}

	// Check that both fields exist
	if !containsField(merged, "name") {
		t.Error("Merged view should contain name field")
	}
	if !containsField(merged, "email") {
		t.Error("Merged view should contain email field")
	}
}

func TestViewInheritanceManager_MergeView_After(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	vim := NewViewInheritanceManager(pool)

	parentArch := `
		<form>
			<field name="name"/>
			<field name="email"/>
		</form>
	`

	childArch := `
		<xpath expr="//field[@name='name']" position="after">
			<field name="phone"/>
		</xpath>
	`

	merged, err := vim.mergeView(parentArch, childArch, 1)
	if err != nil {
		t.Fatalf("Failed to merge view: %v", err)
	}

	// Verify order: name, phone, email
	nameIndex := findFieldIndex(merged, "name")
	phoneIndex := findFieldIndex(merged, "phone")
	emailIndex := findFieldIndex(merged, "email")

	if nameIndex == -1 || phoneIndex == -1 || emailIndex == -1 {
		t.Error("All fields should exist in merged view")
	}

	if !(nameIndex < phoneIndex && phoneIndex < emailIndex) {
		t.Errorf("Incorrect field order. Expected: name < phone < email, got: name=%d, phone=%d, email=%d",
			nameIndex, phoneIndex, emailIndex)
	}
}

func TestViewInheritanceManager_MergeView_Before(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	vim := NewViewInheritanceManager(pool)

	parentArch := `
		<form>
			<field name="email"/>
		</form>
	`

	childArch := `
		<xpath expr="//field[@name='email']" position="before">
			<field name="name"/>
		</xpath>
	`

	merged, err := vim.mergeView(parentArch, childArch, 1)
	if err != nil {
		t.Fatalf("Failed to merge view: %v", err)
	}

	// Verify order: name, email
	nameIndex := findFieldIndex(merged, "name")
	emailIndex := findFieldIndex(merged, "email")

	if nameIndex == -1 || emailIndex == -1 {
		t.Error("Both fields should exist in merged view")
	}

	if nameIndex >= emailIndex {
		t.Errorf("Name should come before email. name=%d, email=%d", nameIndex, emailIndex)
	}
}

func TestViewInheritanceManager_BuildInheritanceTree(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	vim := NewViewInheritanceManager(pool)

	// Create parent view
	parentID := createTestView(t, pool, ctx, "res.partner", "form", "<form><field name=\"name\"/></form>", nil, "base", "view_parent")

	// Create child view
	childID := createTestView(t, pool, ctx, "res.partner", "form", "<form><field name=\"email\"/></form>", &parentID, "custom", "view_child")

	// Load inheritance graph
	nodes, err := vim.loadInheritanceGraph(ctx)
	if err != nil {
		t.Fatalf("Failed to load inheritance graph: %v", err)
	}

	// Verify nodes exist
	if nodes[parentID] == nil {
		t.Error("Parent node should exist")
	}
	if nodes[childID] == nil {
		t.Error("Child node should exist")
	}

	// Build tree
	rootNodes, err := vim.buildInheritanceTree(ctx, nodes)
	if err != nil {
		t.Fatalf("Failed to build inheritance tree: %v", err)
	}

	// Verify parent is a root node
	foundParent := false
	for _, root := range rootNodes {
		if root.ViewID == parentID {
			foundParent = true
			// Verify child is linked
			if len(root.Children) != 1 {
				t.Errorf("Parent should have 1 child, got %d", len(root.Children))
			}
			if root.Children[0].ViewID != childID {
				t.Error("Child view ID mismatch")
			}
		}
	}
	if !foundParent {
		t.Error("Parent should be a root node")
	}
}

func TestViewInheritanceManager_ParseInheritanceModifications(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	vim := NewViewInheritanceManager(pool)

	tests := []struct {
		name      string
		childArch string
		expected  int // expected number of modifications
	}{
		{
			name: "xpath modification",
			childArch: `
				<xpath expr="//field[@name='name']" position="after">
					<field name="phone"/>
				</xpath>
			`,
			expected: 1,
		},
		{
			name: "field modification",
			childArch: `
				<field name="name" position="after">
					<field name="phone"/>
				</field>
			`,
			expected: 1,
		},
		{
			name: "multiple modifications",
			childArch: `
				<xpath expr="//field[@name='name']" position="after">
					<field name="phone"/>
				</xpath>
				<xpath expr="//field[@name='email']" position="after">
					<field name="website"/>
				</xpath>
			`,
			expected: 2,
		},
		{
			name: "odoo wrapper",
			childArch: `
				<odoo>
					<xpath expr="//field[@name='name']" position="after">
						<field name="phone"/>
					</xpath>
				</odoo>
			`,
			expected: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mods, err := vim.parseInheritanceModifications(tt.childArch)
			if err != nil {
				t.Fatalf("Failed to parse modifications: %v", err)
			}

			if len(mods) != tt.expected {
				t.Errorf("Expected %d modifications, got %d", tt.expected, len(mods))
			}
		})
	}
}

// Helper functions

func createTestView(t *testing.T, pool *db.Pool, ctx context.Context, model, viewType, arch string, inheritID *int, module, externalID string) int {
	t.Helper()

	var viewID int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, inherit_id, priority, active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, 16, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		RETURNING id
	`, externalID, model, viewType, arch, inheritID).Scan(&viewID)
	if err != nil {
		t.Fatalf("Failed to create test view: %v", err)
	}

	// Create external ID
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ($1, $2, 'ir.ui.view', $3)
		ON CONFLICT (module, name) DO UPDATE SET res_id = $3
	`, module, externalID, viewID)
	if err != nil {
		t.Fatalf("Failed to create external ID: %v", err)
	}

	return viewID
}

func containsField(xml, fieldName string) bool {
	pattern := `name="` + fieldName + `"`
	return containsString(xml, pattern)
}

func containsString(s, substr string) bool {
	return strings.Contains(s, substr)
}

func findFieldIndex(xml, fieldName string) int {
	pattern := `name="` + fieldName + `"`
	return findStringIndex(xml, pattern)
}

func findStringIndex(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

func TestViewInheritanceManager_FindFieldEnd(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	vim := NewViewInheritanceManager(pool)

	tests := []struct {
		name       string
		xml        string
		startIndex int
		wantEnd    int
	}{
		{
			name:       "self-closing field",
			xml:        `<form><field name="name"/></form>`,
			startIndex: 6,
			wantEnd:    26,
		},
		{
			name:       "field with closing tag",
			xml:        `<form><field name="name">content</field></form>`,
			startIndex: 6,
			wantEnd:    40,
		},
		{
			name:       "no closing found",
			xml:        `<form><field name="name">`,
			startIndex: 6,
			wantEnd:    25, // fallback to len(xml)
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := vim.findFieldEnd(tt.xml, tt.startIndex)
			if got != tt.wantEnd {
				t.Errorf("findFieldEnd() = %d, want %d", got, tt.wantEnd)
			}
		})
	}
}

func TestViewInheritanceManager_ExtractFieldName(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	vim := NewViewInheritanceManager(pool)

	tests := []struct {
		name         string
		fieldElement string
		wantName     string
	}{
		{
			name:         "simple field",
			fieldElement: `<field name="test_field"/>`,
			wantName:     "test_field",
		},
		{
			name:         "field with other attributes",
			fieldElement: `<field name="user_id" class="oe_edit_only" required="1"/>`,
			wantName:     "user_id",
		},
		{
			name:         "no name attribute",
			fieldElement: `<field class="test"/>`,
			wantName:     "",
		},
		{
			name:         "malformed name attribute",
			fieldElement: `<field name="incomplete`,
			wantName:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := vim.extractFieldName(tt.fieldElement)
			if got != tt.wantName {
				t.Errorf("extractFieldName() = %q, want %q", got, tt.wantName)
			}
		})
	}
}
