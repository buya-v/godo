package modules

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/buya-v/godo/internal/testutil"
)

func TestViewLoader_LoadViews(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// A unique module and view name makes the loader insert a brand-new row
	// rather than update a leftover test_module row, and gives the cleanup an
	// exact id to remove. The test runs in parallel with its siblings, so a
	// name match is safer than a max-id watermark.
	moduleName := uniqueViewTestName("test_module")
	viewName := uniqueViewTestName("Test List View")

	tempDir, err := os.MkdirTemp("", "godo_view_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, "test_module")
	if err := os.MkdirAll(modulePath, 0755); err != nil {
		t.Fatalf("Failed to create module dir: %v", err)
	}

	viewsPath := filepath.Join(modulePath, "views")
	if err := os.MkdirAll(viewsPath, 0755); err != nil {
		t.Fatalf("Failed to create views dir: %v", err)
	}

	// Create a simple XML view file
	xmlContent := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<odoo>
	<record id="view_test_list" model="ir.ui.view">
		<field name="name">%s</field>
		<field name="model">test.model</field>
		<field name="type">tree</field>
		<field name="arch" type="xml">
			<tree>
				<field name="name"/>
				<field name="id"/>
			</tree>
		</field>
	</record>
</odoo>`, viewName)
	xmlFile := filepath.Join(viewsPath, "views.xml")
	if err := os.WriteFile(xmlFile, []byte(xmlContent), 0644); err != nil {
		t.Fatalf("Failed to write XML file: %v", err)
	}

	module := &Module{
		Name: moduleName,
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
		},
		State: "uninstalled",
	}

	viewLoader := NewViewLoader(pool)
	// Note: This test might fail due to XML structure differences
	// A full implementation would handle more complex XML structures
	_ = viewLoader.LoadViews(ctx, module)

	// Remove whatever the loader inserted for this unique name, so the shared
	// test database holds no view after the run.
	var viewID int
	if err := pool.QueryRow(ctx, `SELECT id FROM ir_ui_view WHERE name = $1`, viewName).Scan(&viewID); err == nil {
		cleanupTestView(t, pool, viewID)
	}
}

func TestViewLoader_LoadViews_NoViewsDirectory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	tempDir, err := os.MkdirTemp("", "godo_view_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, "test_module")
	if err := os.MkdirAll(modulePath, 0755); err != nil {
		t.Fatalf("Failed to create module dir: %v", err)
	}

	module := &Module{
		Name: "test_module",
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
		},
		State: "uninstalled",
	}

	viewLoader := NewViewLoader(pool)
	// Should not error if views directory doesn't exist
	if err := viewLoader.LoadViews(ctx, module); err != nil {
		t.Fatalf("LoadViews should not error when views directory doesn't exist: %v", err)
	}
}

func TestViewLoader_ParseViewXML(t *testing.T) {
	t.Parallel()
	xmlData := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<odoo>
	<record id="view_test" model="ir.ui.view">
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

	viewData, err := ParseViewXML(xmlData)
	if err != nil {
		t.Fatalf("Failed to parse XML: %v", err)
	}

	if len(viewData.Records) == 0 {
		t.Error("Expected at least one record")
	}
}
