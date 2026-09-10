package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// handleField handles field commands (add)
func handleField(args []string) {
	if len(args) < 1 {
		printFieldUsage()
		os.Exit(1)
	}

	command := args[0]
	switch command {
	case "add":
		handleFieldAdd(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown field command: %s\n\n", command)
		printFieldUsage()
		os.Exit(1)
	}
}

func printFieldUsage() {
	fmt.Fprintf(os.Stderr, `Usage: godo field <command> [arguments]

Commands:
  add <module> <model> <field_name> <field_type>   Add a field to an existing model

Field types:
  char        String field (VARCHAR)
  text        Text field (TEXT)
  integer     Integer field
  float       Decimal field
  boolean     Boolean field
  date        Date field
  datetime    DateTime field
  many2one    Many-to-one relation
  one2many    One-to-many relation
  many2many   Many-to-many relation

Options:
  --required          Make the field required
  --size <n>          Size for char fields (default: 255)
  --relation <model>  Related model for relational fields
  --help <text>       Help text for the field

Examples:
  godo field add crm lead phone char
  godo field add crm lead email char --required
  godo field add crm lead company_id many2one --relation res.company
  godo field add product product price float --required
`)
}

// FieldAddConfig holds configuration for adding a field
type FieldAddConfig struct {
	ModuleName string
	ModelName  string
	FieldName  string
	FieldType  string
	Required   bool
	Size       int
	Relation   string
	Help       string
}

func handleFieldAdd(args []string) {
	if len(args) < 4 {
		fmt.Fprintf(os.Stderr, `Usage: godo field add <module> <model> <field_name> <field_type> [options]

Examples:
  godo field add crm lead phone char
  godo field add crm lead email char --required
  godo field add crm lead company_id many2one --relation res.company
`)
		os.Exit(1)
	}

	config := FieldAddConfig{
		ModuleName: args[0],
		ModelName:  args[1],
		FieldName:  args[2],
		FieldType:  args[3],
		Required:   false,
		Size:       255,
		Relation:   "",
		Help:       "",
	}

	// Parse optional flags
	for i := 4; i < len(args); i++ {
		switch args[i] {
		case "--required", "-r":
			config.Required = true
		case "--size", "-s":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &config.Size)
				i++
			}
		case "--relation":
			if i+1 < len(args) {
				config.Relation = args[i+1]
				i++
			}
		case "--help", "-h":
			if i+1 < len(args) {
				config.Help = args[i+1]
				i++
			}
		}
	}

	// Validate field type
	validTypes := map[string]bool{
		"char": true, "text": true, "integer": true, "float": true,
		"boolean": true, "date": true, "datetime": true,
		"many2one": true, "one2many": true, "many2many": true,
	}
	if !validTypes[config.FieldType] {
		fmt.Fprintf(os.Stderr, "Error: Invalid field type '%s'\n", config.FieldType)
		fmt.Fprintf(os.Stderr, "Valid types: char, text, integer, float, boolean, date, datetime, many2one, one2many, many2many\n")
		os.Exit(1)
	}

	// Validate relational fields have relation specified
	if (config.FieldType == "many2one" || config.FieldType == "one2many" || config.FieldType == "many2many") && config.Relation == "" {
		fmt.Fprintf(os.Stderr, "Error: Relational field '%s' requires --relation <model>\n", config.FieldType)
		os.Exit(1)
	}

	// Find module path
	modulePath := findModulePathForField(config.ModuleName)
	if modulePath == "" {
		fmt.Fprintf(os.Stderr, "Error: Module '%s' not found\n", config.ModuleName)
		os.Exit(1)
	}

	// Find model file
	modelFile := findModelFile(modulePath, config.ModelName)
	if modelFile == "" {
		fmt.Fprintf(os.Stderr, "Error: Model '%s' not found in module '%s'\n", config.ModelName, config.ModuleName)
		os.Exit(1)
	}

	// Add field to model file
	if err := addFieldToModel(modelFile, config); err != nil {
		fmt.Fprintf(os.Stderr, "Error adding field: %v\n", err)
		os.Exit(1)
	}

	// Create migration for the field
	if err := createFieldMigration(modulePath, config); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Could not create migration: %v\n", err)
	}

	fmt.Printf("✓ Field '%s' added to model '%s.%s'\n", config.FieldName, config.ModuleName, config.ModelName)
	fmt.Println()
	fmt.Println("Files updated:")
	fmt.Printf("  - %s\n", modelFile)
	fmt.Printf("  - %s/migrations/ (new migration)\n", modulePath)
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Println("  1. Review the generated code")
	fmt.Println("  2. Run 'godo migrate up' to apply the migration")
	fmt.Println("  3. Restart the server to load the updated model")
}

func findModulePathForField(moduleName string) string {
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

func findModelFile(modulePath, modelName string) string {
	modelsPath := filepath.Join(modulePath, "models")

	// Try various file name patterns
	patterns := []string{
		modelName + ".go",
		modelName + "_model.go",
		strings.ReplaceAll(modelName, ".", "_") + ".go",
		strings.ReplaceAll(modelName, ".", "_") + "_model.go",
	}

	for _, pattern := range patterns {
		directPath := filepath.Join(modelsPath, pattern)
		if _, err := os.Stat(directPath); !os.IsNotExist(err) {
			return directPath
		}
	}

	// Search for file containing the model registration
	entries, err := os.ReadDir(modelsPath)
	if err != nil {
		return ""
	}

	// Try multiple patterns for model registration
	modelPatterns := []string{
		fmt.Sprintf(`Register\("[^"]*\.%s"`, modelName),
		fmt.Sprintf(`Register\("[^"]*%s"`, strings.ReplaceAll(modelName, "_", ".")),
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}

		filePath := filepath.Join(modelsPath, entry.Name())
		content, err := os.ReadFile(filePath)
		if err != nil {
			continue
		}

		for _, pattern := range modelPatterns {
			re := regexp.MustCompile(pattern)
			if re.Match(content) {
				return filePath
			}
		}
	}

	// Also try matching by file name containing the model name
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		fileName := strings.TrimSuffix(entry.Name(), ".go")
		fileName = strings.TrimSuffix(fileName, "_model")
		if fileName == modelName || strings.Contains(fileName, modelName) {
			return filepath.Join(modelsPath, entry.Name())
		}
	}

	return ""
}

func addFieldToModel(modelFile string, config FieldAddConfig) error {
	content, err := os.ReadFile(modelFile)
	if err != nil {
		return fmt.Errorf("failed to read model file: %w", err)
	}

	contentStr := string(content)

	// Detect which pattern is used
	if strings.Contains(contentStr, "map[string]*registry.Field") {
		// Map-based pattern (like product module)
		return addFieldToMapModel(modelFile, contentStr, config)
	} else if strings.Contains(contentStr, "Fields() []field.Definition") {
		// Struct-based pattern (like scaffold generates)
		return addFieldToStructModel(modelFile, contentStr, config)
	}

	return fmt.Errorf("unrecognized model pattern in file")
}

func addFieldToMapModel(modelFile, content string, config FieldAddConfig) error {
	lines := strings.Split(content, "\n")
	var result []string
	fieldAdded := false

	// Build the map-based field definition
	fieldDef := buildMapFieldDefinition(config)

	for _, line := range lines {
		// Insert before create_date or write_date line
		trimmed := strings.TrimSpace(line)
		if !fieldAdded && (strings.HasPrefix(trimmed, `"create_date":`) || strings.HasPrefix(trimmed, `"write_date":`)) {
			result = append(result, fieldDef)
			fieldAdded = true
		}
		result = append(result, line)
	}

	if !fieldAdded {
		return fmt.Errorf("could not find appropriate location to add field")
	}

	return os.WriteFile(modelFile, []byte(strings.Join(result, "\n")), 0644)
}

func addFieldToStructModel(modelFile, content string, config FieldAddConfig) error {
	lines := strings.Split(content, "\n")
	var result []string
	inFieldsMethod := false
	fieldAdded := false

	// Build the struct-based field definition
	fieldDef := buildFieldDefinition(config)

	for i, line := range lines {
		result = append(result, line)

		// Detect start of Fields() method
		if strings.Contains(line, "func (m *") && strings.Contains(line, "Fields()") {
			inFieldsMethod = true
		}

		// If in Fields method and we find a line with create_date or write_date,
		// insert our field before it
		if inFieldsMethod && !fieldAdded {
			trimmed := strings.TrimSpace(line)
			if strings.Contains(trimmed, `"create_date"`) || strings.Contains(trimmed, `"write_date"`) {
				// Insert the new field before this line
				// Remove the last added line (which is the create_date line)
				result = result[:len(result)-1]
				result = append(result, fieldDef)
				result = append(result, line)
				fieldAdded = true
				inFieldsMethod = false
			}
		}

		// If we hit the closing of the return statement without finding create_date
		if inFieldsMethod && !fieldAdded && strings.TrimSpace(line) == "}" && i > 0 {
			prevLine := strings.TrimSpace(lines[i-1])
			if strings.HasSuffix(prevLine, "},") || strings.HasSuffix(prevLine, "}") {
				// Insert before the closing brace
				result = result[:len(result)-1]
				result = append(result, fieldDef)
				result = append(result, line)
				fieldAdded = true
				inFieldsMethod = false
			}
		}
	}

	if !fieldAdded {
		return fmt.Errorf("could not find appropriate location to add field in Fields() method")
	}

	return os.WriteFile(modelFile, []byte(strings.Join(result, "\n")), 0644)
}

func buildMapFieldDefinition(config FieldAddConfig) string {
	required := "false"
	if config.Required {
		required = "true"
	}

	relation := ""
	if config.Relation != "" {
		relation = config.Relation
	}

	help := toDisplayName(config.FieldName)
	if config.Help != "" {
		help = config.Help
	}

	return fmt.Sprintf(`		"%s": registry.NewField("%s", "%s", "%s", %s, false, false, "%s", "", "", "", nil),`,
		config.FieldName, config.FieldName, config.FieldType, help, required, relation)
}

func buildFieldDefinition(config FieldAddConfig) string {
	var parts []string

	parts = append(parts, fmt.Sprintf(`Name: "%s"`, config.FieldName))
	parts = append(parts, fmt.Sprintf("Type: %s", goFieldTypeForField(config.FieldType)))

	if config.Required {
		parts = append(parts, "Required: true")
	}

	if config.FieldType == "char" && config.Size > 0 {
		parts = append(parts, fmt.Sprintf("Size: %d", config.Size))
	}

	if config.Relation != "" {
		parts = append(parts, fmt.Sprintf(`Relation: "%s"`, config.Relation))
	}

	if config.Help != "" {
		parts = append(parts, fmt.Sprintf(`Help: "%s"`, config.Help))
	}

	return fmt.Sprintf("\t\t{%s},", strings.Join(parts, ", "))
}

func goFieldTypeForField(fieldType string) string {
	switch fieldType {
	case "char":
		return "field.TypeChar"
	case "text":
		return "field.TypeText"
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

func sqlFieldTypeForField(fieldType string) string {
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
		return "BOOLEAN DEFAULT false"
	case "date":
		return "DATE"
	case "datetime":
		return "TIMESTAMP WITH TIME ZONE"
	default:
		return "VARCHAR(255)"
	}
}

func createFieldMigration(modulePath string, config FieldAddConfig) error {
	migrationsPath := filepath.Join(modulePath, "migrations")

	// Ensure migrations directory exists
	if err := os.MkdirAll(migrationsPath, 0755); err != nil {
		return err
	}

	// Find next migration number
	entries, err := os.ReadDir(migrationsPath)
	if err != nil && !os.IsNotExist(err) {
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
	migrationName := fmt.Sprintf("add_%s_to_%s", config.FieldName, config.ModelName)

	upFile := filepath.Join(migrationsPath, fmt.Sprintf("%06d_%s.up.sql", nextNum, migrationName))
	downFile := filepath.Join(migrationsPath, fmt.Sprintf("%06d_%s.down.sql", nextNum, migrationName))

	// Skip migration for one2many and many2many (they don't add columns directly)
	if config.FieldType == "one2many" {
		upContent := fmt.Sprintf(`-- Field %s is a one2many relation
-- No column added to %s table
-- The relation is defined on the related model
`, config.FieldName, tableName)
		downContent := "-- Nothing to rollback for one2many field\n"

		os.WriteFile(upFile, []byte(upContent), 0644)
		return os.WriteFile(downFile, []byte(downContent), 0644)
	}

	if config.FieldType == "many2many" {
		relationTable := fmt.Sprintf("%s_%s_rel", tableName, strings.ReplaceAll(config.Relation, ".", "_"))
		upContent := fmt.Sprintf(`-- Create many2many relation table for %s.%s
CREATE TABLE IF NOT EXISTS %s (
    %s_id INTEGER NOT NULL REFERENCES %s(id) ON DELETE CASCADE,
    %s_id INTEGER NOT NULL REFERENCES %s(id) ON DELETE CASCADE,
    PRIMARY KEY (%s_id, %s_id)
);

CREATE INDEX IF NOT EXISTS idx_%s_%s_id ON %s(%s_id);
CREATE INDEX IF NOT EXISTS idx_%s_%s_id ON %s(%s_id);
`,
			config.ModuleName, config.FieldName,
			relationTable,
			config.ModelName, tableName,
			strings.ReplaceAll(config.Relation, ".", "_"), strings.ReplaceAll(config.Relation, ".", "_"),
			config.ModelName, strings.ReplaceAll(config.Relation, ".", "_"),
			relationTable, config.ModelName, relationTable, config.ModelName,
			relationTable, strings.ReplaceAll(config.Relation, ".", "_"), relationTable, strings.ReplaceAll(config.Relation, ".", "_"),
		)

		downContent := fmt.Sprintf("DROP TABLE IF EXISTS %s;\n", relationTable)

		os.WriteFile(upFile, []byte(upContent), 0644)
		return os.WriteFile(downFile, []byte(downContent), 0644)
	}

	// Regular column
	sqlType := sqlFieldTypeForField(config.FieldType)
	nullable := "NULL"
	if config.Required {
		nullable = "NOT NULL"
	}

	upContent := fmt.Sprintf(`-- Add %s column to %s table
ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s %s;
`,
		config.FieldName, tableName,
		tableName, config.FieldName, sqlType, nullable,
	)

	// Add index for many2one fields
	if config.FieldType == "many2one" {
		upContent += fmt.Sprintf("\nCREATE INDEX IF NOT EXISTS idx_%s_%s ON %s(%s);\n",
			tableName, config.FieldName, tableName, config.FieldName)
	}

	downContent := fmt.Sprintf(`-- Remove %s column from %s table
ALTER TABLE %s DROP COLUMN IF EXISTS %s;
`,
		config.FieldName, tableName,
		tableName, config.FieldName,
	)

	if err := os.WriteFile(upFile, []byte(upContent), 0644); err != nil {
		return err
	}

	return os.WriteFile(downFile, []byte(downContent), 0644)
}

// Helper to read file line by line (not used but useful for future enhancements)
func readLines(filePath string) ([]string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines, scanner.Err()
}
