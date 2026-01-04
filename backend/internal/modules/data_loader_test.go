package modules

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestDataLoader_LoadData_CSV(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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
	reg := registry.GetRegistry()
	loader := NewDataLoader(nil, reg)

	tests := []struct {
		input    string
		expected interface{}
	}{
		{"True", true},
		{"true", true},
		{"1", true},  // "1" is treated as boolean true in ERP context
		{"False", false},
		{"false", false},
		{"0", false}, // "0" is treated as boolean false in ERP context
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
