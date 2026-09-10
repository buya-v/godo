package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"unicode"
)

// ScaffoldConfig holds configuration for scaffolding
type ScaffoldConfig struct {
	ModuleName  string
	DisplayName string
	Author      string
	Description string
	OutputDir   string
}

// handleScaffold creates a new module from a template
func handleScaffold(args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, `Usage: godo scaffold <module_name> [options]

Options:
  --display-name <name>  Display name for the module
  --author <name>        Module author
  --description <desc>   Module description
  --output <path>        Output directory (default: ./modules)

Examples:
  godo scaffold crm
  godo scaffold crm --display-name "Customer Relationship Management" --author "My Company"
  godo scaffold inventory --description "Inventory management module"
`)
		os.Exit(1)
	}

	config := ScaffoldConfig{
		ModuleName:  args[0],
		DisplayName: toDisplayName(args[0]),
		Author:      "godo",
		Description: fmt.Sprintf("The %s module.", toDisplayName(args[0])),
		OutputDir:   getModulesPath(),
	}

	// Parse optional flags
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--display-name":
			if i+1 < len(args) {
				config.DisplayName = args[i+1]
				i++
			}
		case "--author":
			if i+1 < len(args) {
				config.Author = args[i+1]
				i++
			}
		case "--description":
			if i+1 < len(args) {
				config.Description = args[i+1]
				i++
			}
		case "--output":
			if i+1 < len(args) {
				config.OutputDir = args[i+1]
				i++
			}
		}
	}

	// Validate module name
	if !isValidModuleName(config.ModuleName) {
		fmt.Fprintf(os.Stderr, "Error: Invalid module name '%s'. Module names must be lowercase alphanumeric with underscores.\n", config.ModuleName)
		os.Exit(1)
	}

	// Check if module already exists
	modulePath := filepath.Join(config.OutputDir, config.ModuleName)
	if _, err := os.Stat(modulePath); !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: Module '%s' already exists at %s\n", config.ModuleName, modulePath)
		os.Exit(1)
	}

	// Create module structure
	if err := createModuleStructure(config); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating module: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ Module '%s' created successfully at %s\n", config.ModuleName, modulePath)
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Printf("  1. Edit %s/__manifest__.json to configure your module\n", modulePath)
	fmt.Printf("  2. Add models in %s/models/\n", modulePath)
	fmt.Printf("  3. Add views in %s/data/views.xml\n", modulePath)
	fmt.Println("  4. Run 'godo module install " + config.ModuleName + "' to install")
}

func getModulesPath() string {
	paths := []string{"./modules", "./backend/modules", "/app/modules"}
	for _, p := range paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			return p
		}
	}
	return "./modules"
}

func isValidModuleName(name string) bool {
	if len(name) == 0 {
		return false
	}
	for i, r := range name {
		if i == 0 && !unicode.IsLetter(r) {
			return false
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

func toDisplayName(name string) string {
	words := strings.Split(name, "_")
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(string(word[0])) + word[1:]
		}
	}
	return strings.Join(words, " ")
}

func toCamelCase(name string) string {
	words := strings.Split(name, "_")
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(string(word[0])) + word[1:]
		}
	}
	return strings.Join(words, "")
}

func createModuleStructure(config ScaffoldConfig) error {
	modulePath := filepath.Join(config.OutputDir, config.ModuleName)

	// Create directories
	dirs := []string{
		modulePath,
		filepath.Join(modulePath, "models"),
		filepath.Join(modulePath, "data"),
		filepath.Join(modulePath, "static"),
		filepath.Join(modulePath, "migrations"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
	}

	// Create __manifest__.json
	manifest := map[string]interface{}{
		"name":        config.DisplayName,
		"version":     "1.0.0",
		"author":      config.Author,
		"website":     "",
		"description": config.Description,
		"depends":     []string{"base"},
		"data": []string{
			"data/views.xml",
		},
		"auto_install": false,
	}

	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal manifest: %w", err)
	}

	if err := os.WriteFile(filepath.Join(modulePath, "__manifest__.json"), manifestJSON, 0644); err != nil {
		return fmt.Errorf("failed to write manifest: %w", err)
	}

	// Create module.go (main package file)
	moduleGoContent := fmt.Sprintf(`package %s

import (
	// Import models to register them
	_ "%s/modules/%s/models"
)

// This file imports the models package to trigger its init() function
// which registers the module's models in the registry.
`, config.ModuleName, "godo", config.ModuleName)

	if err := os.WriteFile(filepath.Join(modulePath, config.ModuleName+".go"), []byte(moduleGoContent), 0644); err != nil {
		return fmt.Errorf("failed to write module.go: %w", err)
	}

	// Create models/models.go with example model
	modelName := toCamelCase(config.ModuleName)
	modelsContent := fmt.Sprintf(`package models

import (
	"github.com/buya-v/godo/internal/orm/field"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	// Register the %s model
	registry.GetRegistry().Register("%s.%s", &%sModel{})
}

// %sModel represents a %s record
type %sModel struct{}

// Name returns the model's technical name
func (m *%sModel) Name() string {
	return "%s.%s"
}

// Table returns the database table name
func (m *%sModel) Table() string {
	return "%s_%s"
}

// Fields returns the model's field definitions
func (m *%sModel) Fields() []field.Definition {
	return []field.Definition{
		{Name: "id", Type: field.TypeInteger, Required: true, Readonly: true},
		{Name: "name", Type: field.TypeChar, Required: true, Size: 255, Help: "Name"},
		{Name: "active", Type: field.TypeBoolean, Default: true, Help: "Is active"},
		{Name: "description", Type: field.TypeText, Help: "Description"},
		{Name: "sequence", Type: field.TypeInteger, Default: 10, Help: "Sequence order"},
		{Name: "create_date", Type: field.TypeDateTime, Readonly: true},
		{Name: "write_date", Type: field.TypeDateTime, Readonly: true},
	}
}

// Constraints returns model constraints (optional)
func (m *%sModel) Constraints() []registry.Constraint {
	return nil
}

// ComputedFields returns computed field definitions (optional)
func (m *%sModel) ComputedFields() []registry.ComputedField {
	return nil
}
`,
		modelName,
		config.ModuleName, strings.ToLower(config.ModuleName), modelName,
		modelName, config.ModuleName, modelName,
		modelName,
		config.ModuleName, strings.ToLower(config.ModuleName),
		modelName,
		config.ModuleName, strings.ToLower(config.ModuleName),
		modelName,
		modelName,
		modelName,
	)

	if err := os.WriteFile(filepath.Join(modulePath, "models", "models.go"), []byte(modelsContent), 0644); err != nil {
		return fmt.Errorf("failed to write models.go: %w", err)
	}

	// Create data/views.xml
	viewsContent := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<data>
    <!-- %s List View -->
    <record id="%s_list_view" model="ir.ui.view">
        <field name="name">%s.%s.list</field>
        <field name="model">%s.%s</field>
        <field name="type">list</field>
        <field name="arch" type="xml">
            <list>
                <field name="name"/>
                <field name="active"/>
                <field name="sequence"/>
            </list>
        </field>
    </record>

    <!-- %s Form View -->
    <record id="%s_form_view" model="ir.ui.view">
        <field name="name">%s.%s.form</field>
        <field name="model">%s.%s</field>
        <field name="type">form</field>
        <field name="arch" type="xml">
            <form>
                <sheet>
                    <group>
                        <field name="name"/>
                        <field name="active"/>
                        <field name="sequence"/>
                    </group>
                    <group>
                        <field name="description"/>
                    </group>
                </sheet>
            </form>
        </field>
    </record>

    <!-- Menu Items -->
    <record id="%s_menu_root" model="ir.ui.menu">
        <field name="name">%s</field>
        <field name="sequence">50</field>
    </record>

    <record id="%s_menu_list" model="ir.ui.menu">
        <field name="name">%s</field>
        <field name="parent_id" ref="%s_menu_root"/>
        <field name="action">%s_action</field>
        <field name="sequence">10</field>
    </record>

    <!-- Action -->
    <record id="%s_action" model="ir.actions.act_window">
        <field name="name">%s</field>
        <field name="res_model">%s.%s</field>
        <field name="view_mode">list,form</field>
    </record>

    <!-- Access Rights -->
    <record id="access_%s_all" model="ir.model.access">
        <field name="name">%s.%s full access</field>
        <field name="model_id" ref="model_%s_%s"/>
        <field name="perm_read">1</field>
        <field name="perm_write">1</field>
        <field name="perm_create">1</field>
        <field name="perm_unlink">1</field>
        <field name="active">1</field>
    </record>
</data>
`,
		config.DisplayName,
		config.ModuleName, config.ModuleName, strings.ToLower(config.ModuleName), config.ModuleName, strings.ToLower(config.ModuleName),
		config.DisplayName,
		config.ModuleName, config.ModuleName, strings.ToLower(config.ModuleName), config.ModuleName, strings.ToLower(config.ModuleName),
		config.ModuleName, config.DisplayName,
		config.ModuleName, config.DisplayName, config.ModuleName, config.ModuleName,
		config.ModuleName, config.DisplayName, config.ModuleName, strings.ToLower(config.ModuleName),
		config.ModuleName, config.ModuleName, strings.ToLower(config.ModuleName), config.ModuleName, strings.ToLower(config.ModuleName),
	)

	if err := os.WriteFile(filepath.Join(modulePath, "data", "views.xml"), []byte(viewsContent), 0644); err != nil {
		return fmt.Errorf("failed to write views.xml: %w", err)
	}

	// Create .gitkeep in static directory
	if err := os.WriteFile(filepath.Join(modulePath, "static", ".gitkeep"), []byte(""), 0644); err != nil {
		return fmt.Errorf("failed to write .gitkeep: %w", err)
	}

	// Create initial migration
	migrationContent := fmt.Sprintf(`-- Create %s table
CREATE TABLE IF NOT EXISTS %s_%s (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    active BOOLEAN DEFAULT true,
    description TEXT,
    sequence INTEGER DEFAULT 10,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes
CREATE INDEX IF NOT EXISTS idx_%s_%s_name ON %s_%s(name);
CREATE INDEX IF NOT EXISTS idx_%s_%s_active ON %s_%s(active);

-- Add trigger for write_date
CREATE OR REPLACE FUNCTION update_%s_%s_write_date()
RETURNS TRIGGER AS $$
BEGIN
    NEW.write_date = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_%s_%s_write_date ON %s_%s;
CREATE TRIGGER trigger_%s_%s_write_date
    BEFORE UPDATE ON %s_%s
    FOR EACH ROW
    EXECUTE FUNCTION update_%s_%s_write_date();
`,
		config.ModuleName,
		config.ModuleName, strings.ToLower(config.ModuleName),
		config.ModuleName, strings.ToLower(config.ModuleName), config.ModuleName, strings.ToLower(config.ModuleName),
		config.ModuleName, strings.ToLower(config.ModuleName), config.ModuleName, strings.ToLower(config.ModuleName),
		config.ModuleName, strings.ToLower(config.ModuleName),
		config.ModuleName, strings.ToLower(config.ModuleName), config.ModuleName, strings.ToLower(config.ModuleName),
		config.ModuleName, strings.ToLower(config.ModuleName), config.ModuleName, strings.ToLower(config.ModuleName),
		config.ModuleName, strings.ToLower(config.ModuleName),
	)

	if err := os.WriteFile(filepath.Join(modulePath, "migrations", "000001_create_tables.up.sql"), []byte(migrationContent), 0644); err != nil {
		return fmt.Errorf("failed to write migration: %w", err)
	}

	// Create down migration
	downMigrationContent := fmt.Sprintf(`-- Drop %s table
DROP TRIGGER IF EXISTS trigger_%s_%s_write_date ON %s_%s;
DROP FUNCTION IF EXISTS update_%s_%s_write_date();
DROP TABLE IF EXISTS %s_%s;
`,
		config.ModuleName,
		config.ModuleName, strings.ToLower(config.ModuleName), config.ModuleName, strings.ToLower(config.ModuleName),
		config.ModuleName, strings.ToLower(config.ModuleName),
		config.ModuleName, strings.ToLower(config.ModuleName),
	)

	if err := os.WriteFile(filepath.Join(modulePath, "migrations", "000001_create_tables.down.sql"), []byte(downMigrationContent), 0644); err != nil {
		return fmt.Errorf("failed to write down migration: %w", err)
	}

	return nil
}

// Template functions for generating code
var templateFuncs = template.FuncMap{
	"title":     strings.Title,
	"lower":     strings.ToLower,
	"upper":     strings.ToUpper,
	"camelCase": toCamelCase,
}
