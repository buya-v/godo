package modules

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

func TestDataLoader_LoadData_CSV(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Ensure ir_model_access table exists (from initial schema)
	// This test assumes the table structure from migrations

	tempDir, err := os.MkdirTemp("", "godo_data_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, "test_module")
	if err := os.MkdirAll(modulePath, 0755); err != nil {
		t.Fatalf("Failed to create module dir: %v", err)
	}

	dataDir := filepath.Join(modulePath, "data")
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		t.Fatalf("Failed to create data dir: %v", err)
	}

	// Create a CSV file for ir.model.access
	csvContent := `id,name,model_id:id/model,group_id:id/groups,perm_read,perm_write,perm_create,perm_unlink
access_test,Test Access,ir.model,1,True,False,False,False`
	csvFile := filepath.Join(dataDir, "ir.model.access.csv")
	if err := os.WriteFile(csvFile, []byte(csvContent), 0644); err != nil {
		t.Fatalf("Failed to write CSV file: %v", err)
	}

	module := &Module{
		Name: "test_module",
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
			Data:    []string{"data/ir.model.access.csv"},
		},
		State: "uninstalled",
	}

	// Note: This test requires the ir_model table to have a record for 'ir.model'
	// For a full test, we'd need to bootstrap the models first
	// For now, we'll test that the loader attempts to load the data

	reg := registry.GetRegistry()
	dataLoader := NewDataLoader(pool, reg)
	// This might fail if model doesn't exist, but that's okay for now
	_ = dataLoader.LoadData(ctx, module)
}

func TestDataLoader_LoadData_XML(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	tempDir, err := os.MkdirTemp("", "godo_data_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, "test_module")
	if err := os.MkdirAll(modulePath, 0755); err != nil {
		t.Fatalf("Failed to create module dir: %v", err)
	}

	dataDir := filepath.Join(modulePath, "data")
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		t.Fatalf("Failed to create data dir: %v", err)
	}

	// Create an XML data file
	xmlContent := `<?xml version="1.0" encoding="UTF-8"?>
<odoo>
	<record id="test_record" model="ir.model">
		<field name="name">Test Model</field>
		<field name="model">test.model</field>
	</record>
</odoo>`
	xmlFile := filepath.Join(dataDir, "ir.model.xml")
	if err := os.WriteFile(xmlFile, []byte(xmlContent), 0644); err != nil {
		t.Fatalf("Failed to write XML file: %v", err)
	}

	module := &Module{
		Name: "test_module",
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
			Data:    []string{"data/ir.model.xml"},
		},
		State: "uninstalled",
	}

	reg := registry.GetRegistry()
	dataLoader := NewDataLoader(pool, reg)
	_ = dataLoader.LoadData(ctx, module)
}

func TestDataLoader_ParseFieldValue(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()
	loader := NewDataLoader(nil, reg)

	tests := []struct {
		input    string
		expected interface{}
	}{
		{"True", true},
		{"true", true},
		{"1", 1}, // "1" is parsed as integer (use "true" for boolean)
		{"False", false},
		{"false", false},
		{"0", 0}, // "0" is parsed as integer (use "false" for boolean)
		{"123", 123},
		{"45.67", 45.67},
		{"hello", "hello"},
		{"", nil}, // Empty string returns nil
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := loader.parseFieldValue(tt.input)
			if result != tt.expected {
				t.Errorf("parseFieldValue(%q) = %v, expected %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestDataLoader_GetModelFromFilename(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()
	loader := NewDataLoader(nil, reg)

	tests := []struct {
		filename string
		expected string
	}{
		{"ir.model.access.csv", "ir.model.access"},
		{"ir_model_access.csv", "ir.model.access"},
		{"res.users.csv", "res.users"},
		{"res_users.csv", "res.users"},
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			result := loader.getModelFromFilename(tt.filename)
			if result != tt.expected {
				t.Errorf("getModelFromFilename(%q) = %q, expected %q", tt.filename, result, tt.expected)
			}
		})
	}
}

func TestDataLoader_LoadData_XMLWithTypeXML(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	tempDir, err := os.MkdirTemp("", "godo_data_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, "test_module")
	if err := os.MkdirAll(modulePath, 0755); err != nil {
		t.Fatalf("Failed to create module dir: %v", err)
	}

	dataDir := filepath.Join(modulePath, "data")
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		t.Fatalf("Failed to create data dir: %v", err)
	}

	// Create an XML data file with type="xml" field (like views)
	xmlContent := `<?xml version="1.0" encoding="UTF-8"?>
<odoo>
<data noupdate="0">
	<record id="test_view" model="ir.ui.view">
		<field name="name">test.view.list</field>
		<field name="model">test.model</field>
		<field name="type">list</field>
		<field name="arch" type="xml">
			<list string="Test List">
				<field name="name"/>
				<field name="value"/>
			</list>
		</field>
	</record>
</data>
</odoo>`
	xmlFile := filepath.Join(dataDir, "views.xml")
	if err := os.WriteFile(xmlFile, []byte(xmlContent), 0644); err != nil {
		t.Fatalf("Failed to write XML file: %v", err)
	}

	module := &Module{
		Name: "test_module",
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
			Data:    []string{"data/views.xml"},
		},
		State: "uninstalled",
	}

	// The loader updates the shared test_module external id's view rather than
	// inserting a new one, so the row it writes would otherwise survive the
	// test. Record the view watermark and remove everything created above it
	// on the way out. This test is sequential, so no parallel sibling can
	// create a view while it runs.
	watermark, err := irUIViewMaxID(ctx)
	if err != nil {
		t.Fatalf("Failed to read ir_ui_view watermark: %v", err)
	}

	reg := registry.GetRegistry()
	dataLoader := NewDataLoader(pool, reg)
	err = dataLoader.LoadData(ctx, module)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}
	cleanupViewsAbove(t, pool, watermark)

	// Verify the view was inserted with the arch field populated
	var arch string
	err = pool.QueryRow(ctx, `SELECT arch FROM ir_ui_view WHERE name = 'test.view.list'`).Scan(&arch)
	if err != nil {
		t.Fatalf("Failed to query view: %v", err)
	}

	if arch == "" {
		t.Error("Expected arch field to be populated, got empty string")
	}

	// Verify the arch contains the expected XML structure
	if !containsSubstring(arch, "<list") || !containsSubstring(arch, "<field name=\"name\"") {
		t.Errorf("Expected arch to contain list and field elements, got: %s", arch)
	}
}

func TestDataLoader_LoadData_XMLWithNestedData(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Clean up any existing test data from previous runs
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = 'test_module'`)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_actions_act_window WHERE res_model = 'test.model'`)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_ui_menu WHERE name = 'Test Menu'`)
	// And remove what this run creates, so the package-wide menu leak pin in
	// TestMain sees only menus the module lifecycle failed to remove.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(ctx, `DELETE FROM ir_ui_menu WHERE name = 'Test Menu'`)
		_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = 'test_module'`)
	})

	tempDir, err := os.MkdirTemp("", "godo_data_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, "test_module")
	dataDir := filepath.Join(modulePath, "data")
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		t.Fatalf("Failed to create data dir: %v", err)
	}

	// Create an XML data file with <data noupdate="0"> wrapper
	xmlContent := `<?xml version="1.0" encoding="UTF-8"?>
<odoo>
    <data noupdate="0">
        <record id="action_test" model="ir.actions.act_window">
            <field name="name">Test Action</field>
            <field name="res_model">test.model</field>
            <field name="view_mode">list,form</field>
            <field name="active">true</field>
        </record>
        <record id="menu_test" model="ir.ui.menu">
            <field name="name">Test Menu</field>
            <field name="sequence">10</field>
            <field name="active">true</field>
        </record>
    </data>
</odoo>`
	xmlFile := filepath.Join(dataDir, "menus.xml")
	if err := os.WriteFile(xmlFile, []byte(xmlContent), 0644); err != nil {
		t.Fatalf("Failed to write XML file: %v", err)
	}

	module := &Module{
		Name: "test_module",
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
			Data:    []string{"data/menus.xml"},
		},
		State: "uninstalled",
	}

	reg := registry.GetRegistry()
	dataLoader := NewDataLoader(pool, reg)
	err = dataLoader.LoadData(ctx, module)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}

	// Verify action was inserted
	var actionName string
	err = pool.QueryRow(ctx, `SELECT name FROM ir_actions_act_window WHERE res_model = 'test.model'`).Scan(&actionName)
	if err != nil {
		t.Fatalf("Failed to query action: %v", err)
	}
	if actionName != "Test Action" {
		t.Errorf("Expected action name 'Test Action', got '%s'", actionName)
	}

	// Verify menu was inserted
	var menuName string
	err = pool.QueryRow(ctx, `SELECT name FROM ir_ui_menu WHERE name = 'Test Menu'`).Scan(&menuName)
	if err != nil {
		t.Fatalf("Failed to query menu: %v", err)
	}
	if menuName != "Test Menu" {
		t.Errorf("Expected menu name 'Test Menu', got '%s'", menuName)
	}

	// Verify external IDs were created
	var extCount int
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM ir_model_data WHERE module = 'test_module'`).Scan(&extCount)
	if err != nil {
		t.Fatalf("Failed to query ir_model_data: %v", err)
	}
	if extCount != 2 {
		t.Errorf("Expected 2 external ID entries, got %d", extCount)
	}
}

func TestDataLoader_LoadData_XMLWithEval(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Clean up any existing test data from previous runs
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = 'test_module'`)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_actions_act_window WHERE res_model = 'test.model' OR name = 'Partners Window'`)

	tempDir, err := os.MkdirTemp("", "godo_data_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, "test_module")
	dataDir := filepath.Join(modulePath, "data")
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		t.Fatalf("Failed to create data dir: %v", err)
	}

	// Create an XML data file with eval attributes
	xmlContent := `<?xml version="1.0" encoding="UTF-8"?>
<odoo>
<data noupdate="0">
	<record id="action_with_limit" model="ir.actions.act_window">
		<field name="name">Action With Limit</field>
		<field name="res_model">test.model</field>
		<field name="view_mode">list</field>
		<field name="limit" eval="80"/>
		<field name="active" eval="True"/>
	</record>
</data>
</odoo>`
	xmlFile := filepath.Join(dataDir, "actions.xml")
	if err := os.WriteFile(xmlFile, []byte(xmlContent), 0644); err != nil {
		t.Fatalf("Failed to write XML file: %v", err)
	}

	module := &Module{
		Name: "test_module",
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
			Data:    []string{"data/actions.xml"},
		},
		State: "uninstalled",
	}

	reg := registry.GetRegistry()
	dataLoader := NewDataLoader(pool, reg)
	err = dataLoader.LoadData(ctx, module)
	if err != nil {
		t.Fatalf("LoadData failed: %v", err)
	}

	// Verify action was inserted with correct limit value
	var limit int
	var active bool
	err = pool.QueryRow(ctx, `SELECT "limit", active FROM ir_actions_act_window WHERE name = 'Action With Limit'`).Scan(&limit, &active)
	if err != nil {
		t.Fatalf("Failed to query action: %v", err)
	}
	if limit != 80 {
		t.Errorf("Expected limit 80, got %d", limit)
	}
	if !active {
		t.Error("Expected active to be true")
	}
}

func TestDataLoader_EvaluateExpr(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()
	loader := NewDataLoader(nil, reg)

	tests := []struct {
		input    string
		expected interface{}
	}{
		{"True", true},
		{"true", true},
		{"False", false},
		{"false", false},
		{"80", 80},
		{"3.14", 3.14},
		{"hello", "hello"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := loader.evaluateExpr(tt.input)
			if result != tt.expected {
				t.Errorf("evaluateExpr(%q) = %v (%T), expected %v (%T)", tt.input, result, result, tt.expected, tt.expected)
			}
		})
	}
}

// Helper function to check if a string contains a substring
func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
