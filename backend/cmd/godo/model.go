package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// handleModel handles model commands (add, list)
func handleModel(args []string) {
	if len(args) < 1 {
		printModelUsage()
		os.Exit(1)
	}

	command := args[0]
	switch command {
	case "add":
		handleModelAdd(args[1:])
	case "list":
		handleModelList(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown model command: %s\n\n", command)
		printModelUsage()
		os.Exit(1)
	}
}

func printModelUsage() {
	fmt.Fprintf(os.Stderr, `Usage: godo model <command> [arguments]

Commands:
  add <module> <model_name>   Add a new model to an existing module
  list <module>               List models in a module

Examples:
  godo model add crm lead
  godo model add inventory stock_move --fields "name:char,quantity:integer,date:datetime"
  godo model list crm
`)
}

// ModelConfig holds configuration for model generation
type ModelConfig struct {
	ModuleName string
	ModelName  string
	Fields     []FieldDef
}

// FieldDef represents a field definition
type FieldDef struct {
	Name     string
	Type     string
	Required bool
	Size     int
}

func handleModelAdd(args []string) {
	if len(args) < 2 {
		fmt.Fprintf(os.Stderr, `Usage: godo model add <module> <model_name> [options]

Options:
  --fields <fields>   Comma-separated field definitions (name:type)
                      Types: char, text, integer, float, boolean, date, datetime, many2one

Examples:
  godo model add crm lead
  godo model add crm lead --fields "name:char,email:char,phone:char,company_id:many2one"
`)
		os.Exit(1)
	}

	moduleName := args[0]
	modelName := args[1]

	config := ModelConfig{
		ModuleName: moduleName,
		ModelName:  modelName,
		Fields:     defaultFields(),
	}

	// Parse optional flags
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--fields":
			if i+1 < len(args) {
				config.Fields = append(config.Fields, parseFields(args[i+1])...)
				i++
			}
		}
	}

	// Validate model name
	if !isValidModelName(modelName) {
		fmt.Fprintf(os.Stderr, "Error: Invalid model name '%s'. Model names must be lowercase alphanumeric with underscores.\n", modelName)
		os.Exit(1)
	}

	// Find module path
	modulePath := findModulePath(moduleName)
	if modulePath == "" {
		fmt.Fprintf(os.Stderr, "Error: Module '%s' not found. Make sure the module exists.\n", moduleName)
		os.Exit(1)
	}

	// Check if model file already exists
	modelFileName := modelName + ".go"
	modelFilePath := filepath.Join(modulePath, "models", modelFileName)
	if _, err := os.Stat(modelFilePath); !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: Model file '%s' already exists at %s\n", modelFileName, modelFilePath)
		os.Exit(1)
	}

	// Create model file
	if err := createModelFile(config, modelFilePath); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating model: %v\n", err)
		os.Exit(1)
	}

	// Create migration file
	if err := createModelMigration(config, modulePath); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Could not create migration: %v\n", err)
	}

	// Update views.xml with default view
	if err := appendToViewsXML(config, modulePath); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Could not update views.xml: %v\n", err)
	}

	fmt.Printf("✓ Model '%s.%s' created successfully\n", moduleName, modelName)
	fmt.Println()
	fmt.Println("Files created/updated:")
	fmt.Printf("  - %s\n", modelFilePath)
	fmt.Printf("  - %s/migrations/ (new migration)\n", modulePath)
	fmt.Printf("  - %s/data/views.xml (updated)\n", modulePath)
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Printf("  1. Review and customize %s\n", modelFilePath)
	fmt.Println("  2. Run 'godo migrate up' to apply the migration")
	fmt.Println("  3. Restart the server to load the new model")
}

func handleModelList(args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: godo model list <module>\n")
		os.Exit(1)
	}

	moduleName := args[0]
	modulePath := findModulePath(moduleName)
	if modulePath == "" {
		fmt.Fprintf(os.Stderr, "Error: Module '%s' not found.\n", moduleName)
		os.Exit(1)
	}

	modelsPath := filepath.Join(modulePath, "models")
	entries, err := os.ReadDir(modelsPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading models directory: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Models in module '%s':\n", moduleName)
	fmt.Println(strings.Repeat("-", 40))

	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			name := strings.TrimSuffix(entry.Name(), ".go")
			fmt.Printf("  %s.%s\n", moduleName, name)
		}
	}
}

func isValidModelName(name string) bool {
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

func findModulePath(moduleName string) string {
	paths := []string{
		filepath.Join("./modules", moduleName),
		filepath.Join("./backend/modules", moduleName),
		filepath.Join("/app/modules", moduleName),
	}

	for _, p := range paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			return p
		}
	}
	return ""
}

func defaultFields() []FieldDef {
	return []FieldDef{
		{Name: "id", Type: "integer", Required: true},
		{Name: "name", Type: "char", Required: true, Size: 255},
		{Name: "active", Type: "boolean", Required: false},
		{Name: "create_date", Type: "datetime", Required: false},
		{Name: "write_date", Type: "datetime", Required: false},
	}
}

func parseFields(fieldsStr string) []FieldDef {
	var fields []FieldDef
	parts := strings.Split(fieldsStr, ",")
	for _, part := range parts {
		kv := strings.Split(strings.TrimSpace(part), ":")
		if len(kv) >= 2 {
			field := FieldDef{
				Name: strings.TrimSpace(kv[0]),
				Type: strings.TrimSpace(kv[1]),
			}
			if field.Type == "char" {
				field.Size = 255
			}
			fields = append(fields, field)
		}
	}
	return fields
}

func goFieldType(fieldType string) string {
	switch fieldType {
	case "char", "text":
		return "field.TypeChar"
	case "integer":
		return "field.TypeInteger"
	case "float":
		return "field.TypeFloat"
	case "boolean":
		return "field.TypeBoolean"
	case "date":
		return "field.TypeDate"
	case "datetime":
		return "field.TypeDateTime"
	case "many2one":
		return "field.TypeMany2one"
	case "one2many":
		return "field.TypeOne2many"
	case "many2many":
		return "field.TypeMany2many"
	default:
		return "field.TypeChar"
	}
}

func sqlFieldType(fieldType string) string {
	switch fieldType {
	case "char":
		return "VARCHAR(255)"
	case "text":
		return "TEXT"
	case "integer", "many2one":
		return "INTEGER"
	case "float":
		return "DECIMAL(15,2)"
	case "boolean":
		return "BOOLEAN DEFAULT true"
	case "date":
		return "DATE"
	case "datetime":
		return "TIMESTAMP WITH TIME ZONE"
	default:
		return "VARCHAR(255)"
	}
}

func createModelFile(config ModelConfig, filePath string) error {
	modelName := toCamelCase(config.ModelName)

	// Standard fields that are always included in the template
	standardFields := map[string]bool{
		"id":          true,
		"name":        true,
		"active":      true,
		"create_date": true,
		"write_date":  true,
	}

	var fieldDefs strings.Builder
	for _, f := range config.Fields {
		// Skip standard fields - they're already in the template
		if standardFields[f.Name] {
			continue
		}
		required := "false"
		if f.Required {
			required = "true"
		}
		fieldDefs.WriteString(fmt.Sprintf("\t\t{Name: \"%s\", Type: %s, Required: %s},\n", f.Name, goFieldType(f.Type), required))
	}

	content := fmt.Sprintf(`package models

import (
	"github.com/buya-v/godo/internal/orm/field"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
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
		{Name: "name", Type: field.TypeChar, Required: true, Size: 255},
		{Name: "active", Type: field.TypeBoolean, Default: true},
%s		{Name: "create_date", Type: field.TypeDateTime, Readonly: true},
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
		config.ModuleName, config.ModelName, modelName,
		modelName, config.ModelName, modelName,
		modelName,
		config.ModuleName, config.ModelName,
		modelName,
		config.ModuleName, config.ModelName,
		modelName,
		fieldDefs.String(),
		modelName,
		modelName,
	)

	return os.WriteFile(filePath, []byte(content), 0644)
}

func createModelMigration(config ModelConfig, modulePath string) error {
	migrationsPath := filepath.Join(modulePath, "migrations")

	// Find next migration number
	entries, err := os.ReadDir(migrationsPath)
	if err != nil {
		return err
	}

	maxNum := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".up.sql") {
			var num int
			fmt.Sscanf(entry.Name(), "%06d_", &num)
			if num > maxNum {
				maxNum = num
			}
		}
	}

	nextNum := maxNum + 1
	tableName := fmt.Sprintf("%s_%s", config.ModuleName, config.ModelName)

	// Build column definitions
	var columns strings.Builder
	columns.WriteString("    id SERIAL PRIMARY KEY,\n")
	columns.WriteString("    name VARCHAR(255) NOT NULL,\n")
	columns.WriteString("    active BOOLEAN DEFAULT true,\n")

	for _, f := range config.Fields {
		if f.Name == "id" || f.Name == "name" || f.Name == "active" || f.Name == "create_date" || f.Name == "write_date" {
			continue
		}
		columns.WriteString(fmt.Sprintf("    %s %s,\n", f.Name, sqlFieldType(f.Type)))
	}

	columns.WriteString("    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,\n")
	columns.WriteString("    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP")

	upContent := fmt.Sprintf(`-- Create %s table
CREATE TABLE IF NOT EXISTS %s (
%s
);

-- Create indexes
CREATE INDEX IF NOT EXISTS idx_%s_name ON %s(name);
CREATE INDEX IF NOT EXISTS idx_%s_active ON %s(active);

-- Add trigger for write_date
CREATE OR REPLACE FUNCTION update_%s_write_date()
RETURNS TRIGGER AS $$
BEGIN
    NEW.write_date = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_%s_write_date ON %s;
CREATE TRIGGER trigger_%s_write_date
    BEFORE UPDATE ON %s
    FOR EACH ROW
    EXECUTE FUNCTION update_%s_write_date();
`,
		tableName, tableName, columns.String(),
		tableName, tableName,
		tableName, tableName,
		tableName,
		tableName, tableName,
		tableName, tableName,
		tableName,
	)

	downContent := fmt.Sprintf(`-- Drop %s table
DROP TRIGGER IF EXISTS trigger_%s_write_date ON %s;
DROP FUNCTION IF EXISTS update_%s_write_date();
DROP TABLE IF EXISTS %s;
`,
		tableName,
		tableName, tableName,
		tableName,
		tableName,
	)

	upPath := filepath.Join(migrationsPath, fmt.Sprintf("%06d_create_%s.up.sql", nextNum, config.ModelName))
	downPath := filepath.Join(migrationsPath, fmt.Sprintf("%06d_create_%s.down.sql", nextNum, config.ModelName))

	if err := os.WriteFile(upPath, []byte(upContent), 0644); err != nil {
		return err
	}

	return os.WriteFile(downPath, []byte(downContent), 0644)
}

func appendToViewsXML(config ModelConfig, modulePath string) error {
	viewsPath := filepath.Join(modulePath, "data", "views.xml")

	// Read existing content
	content, err := os.ReadFile(viewsPath)
	if err != nil {
		return err
	}

	// Check if model views already exist
	modelViewID := fmt.Sprintf("%s_%s_list_view", config.ModuleName, config.ModelName)
	if strings.Contains(string(content), modelViewID) {
		return nil // Views already exist
	}

	// Find closing </data> tag and insert before it
	closingTag := "</data>"
	idx := strings.LastIndex(string(content), closingTag)
	if idx == -1 {
		return fmt.Errorf("could not find closing </data> tag")
	}

	displayName := toDisplayName(config.ModelName)
	newViews := fmt.Sprintf(`
    <!-- %s List View -->
    <record id="%s_%s_list_view" model="ir.ui.view">
        <field name="name">%s.%s.list</field>
        <field name="model">%s.%s</field>
        <field name="type">list</field>
        <field name="arch" type="xml">
            <list>
                <field name="name"/>
                <field name="active"/>
            </list>
        </field>
    </record>

    <!-- %s Form View -->
    <record id="%s_%s_form_view" model="ir.ui.view">
        <field name="name">%s.%s.form</field>
        <field name="model">%s.%s</field>
        <field name="type">form</field>
        <field name="arch" type="xml">
            <form>
                <sheet>
                    <group>
                        <field name="name"/>
                        <field name="active"/>
                    </group>
                </sheet>
            </form>
        </field>
    </record>

    <!-- %s Action -->
    <record id="%s_%s_action" model="ir.actions.act_window">
        <field name="name">%s</field>
        <field name="res_model">%s.%s</field>
        <field name="view_mode">list,form</field>
    </record>

    <!-- %s Access Rights -->
    <record id="access_%s_%s_all" model="ir.model.access">
        <field name="name">%s.%s full access</field>
        <field name="model_id" ref="model_%s_%s"/>
        <field name="perm_read">1</field>
        <field name="perm_write">1</field>
        <field name="perm_create">1</field>
        <field name="perm_unlink">1</field>
        <field name="active">1</field>
    </record>

`,
		displayName,
		config.ModuleName, config.ModelName, config.ModuleName, config.ModelName, config.ModuleName, config.ModelName,
		displayName,
		config.ModuleName, config.ModelName, config.ModuleName, config.ModelName, config.ModuleName, config.ModelName,
		displayName,
		config.ModuleName, config.ModelName, displayName, config.ModuleName, config.ModelName,
		displayName,
		config.ModuleName, config.ModelName, config.ModuleName, config.ModelName, config.ModuleName, config.ModelName,
	)

	newContent := string(content[:idx]) + newViews + closingTag + "\n"
	return os.WriteFile(viewsPath, []byte(newContent), 0644)
}
