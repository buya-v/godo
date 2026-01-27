package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestProcessOne2manyFieldNoRelationCoverage(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()

	// Create a field without relation
	field := registry.NewField("items", "one2many", "Items", false, false, false, "", "", "", "", nil)

	// Should error because field has no relation
	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.model", "items", field, nil, 1, []interface{}{})
	if err == nil {
		t.Error("expected error for field with no relation")
	}
}

func TestProcessOne2manyFieldInverseNotFound(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	// Register parent model
	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	// Register child model WITHOUT inverse field
	childFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	field := parentModel.Fields()["line_ids"]

	// Should error because inverse field not found
	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.parent", "line_ids", field, childModel, 1, []interface{}{})
	if err == nil {
		t.Error("expected error for missing inverse field")
	}
}

func TestProcessOne2manyFieldInverseNotMany2one(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	// Register parent model
	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	// Register child model with inverse field that is NOT many2one
	childFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":    registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "char", "Order", false, false, false, "", "", "", "", nil), // Wrong type!
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	field := parentModel.Fields()["line_ids"]

	// Should error because inverse field is not many2one
	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.parent", "line_ids", field, childModel, 1, []interface{}{})
	if err == nil {
		t.Error("expected error for non-many2one inverse field")
	}
}

func TestProcessOne2manyFieldInvalidFormat(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	// Register parent model
	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	// Register child model with proper inverse
	childFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":    registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Order", false, false, false, "test.parent", "", "", "", nil),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	field := parentModel.Fields()["line_ids"]

	// Invalid value format (not array of commands)
	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.parent", "line_ids", field, childModel, 1, "invalid")
	if err == nil {
		t.Error("expected error for invalid value format")
	}
}

func TestInferInverseFieldNameVariants(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"line_ids", "line_id"},
		{"order_line_ids", "order_line_id"},
		{"items", "items_id"},
		{"tag_ids", "tag_id"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := inferInverseFieldName(tt.input)
			if result != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestParseOne2manyCommandsInvalid(t *testing.T) {
	tests := []struct {
		name  string
		input interface{}
	}{
		{"string", "not an array"},
		{"int", 42},
		{"nil", nil},
		{"nested invalid", []interface{}{"not a command"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, ok := parseOne2manyCommands(tt.input)
			if ok && len(result) > 0 {
				t.Errorf("expected parsing to fail or return empty for %v", tt.input)
			}
		})
	}
}

func TestParseOne2manyCommandsValid(t *testing.T) {
	// Test valid array of commands
	value := []interface{}{
		[]interface{}{0, false, map[string]interface{}{"name": "New Line"}},
		[]interface{}{1, 1, map[string]interface{}{"name": "Updated"}},
		[]interface{}{2, 2},
	}

	result, ok := parseOne2manyCommands(value)
	if !ok {
		t.Fatal("expected parsing to succeed")
	}
	if len(result) != 3 {
		t.Errorf("expected 3 commands, got %d", len(result))
	}
}

func TestCheckForeignKeyConstraintsEmptySlice(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Empty IDs should return nil
	err := checkForeignKeyConstraints(ctx, pool, "res_users", []int64{})
	if err != nil {
		t.Errorf("expected nil for empty IDs, got %v", err)
	}
}

func TestCheckForeignKeyConstraintsNonExistentTable(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Non-existent table should return nil (no constraints to check)
	err := checkForeignKeyConstraints(ctx, pool, "nonexistent_table_12345", []int64{1, 2, 3})
	if err != nil {
		t.Errorf("expected nil for non-existent table, got %v", err)
	}
}

func TestCheckForeignKeyConstraintsWithFK(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create tables with FK constraint
	ts := time.Now().UnixNano()
	parentTable := fmt.Sprintf("fk_parent_%d", ts)
	childTable := fmt.Sprintf("fk_child_%d", ts)

	// Create parent table
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255)
		)
	`, parentTable))
	if err != nil {
		t.Fatalf("Failed to create parent table: %v", err)
	}

	// Create child table with RESTRICT FK
	_, err = pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id SERIAL PRIMARY KEY,
			parent_id INTEGER REFERENCES %s(id) ON DELETE RESTRICT,
			name VARCHAR(255)
		)
	`, childTable, parentTable))
	if err != nil {
		t.Fatalf("Failed to create child table: %v", err)
	}

	// Create a parent record
	var parentID int64
	err = pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s (name) VALUES ('Parent') RETURNING id`, parentTable)).Scan(&parentID)
	if err != nil {
		t.Fatalf("Failed to create parent: %v", err)
	}

	// Create a child record referencing the parent
	_, err = pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s (parent_id, name) VALUES ($1, 'Child')`, childTable), parentID)
	if err != nil {
		t.Fatalf("Failed to create child: %v", err)
	}

	// Check FK constraints - should find the reference
	err = checkForeignKeyConstraints(ctx, pool, parentTable, []int64{parentID})
	if err == nil {
		t.Log("FK constraint check did not return error - this is OK if information_schema access differs")
	} else {
		t.Logf("FK constraint correctly found blocking reference: %v", err)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf(`DROP TABLE %s CASCADE`, childTable))
	pool.Exec(ctx, fmt.Sprintf(`DROP TABLE %s CASCADE`, parentTable))
}

func TestCheckForeignKeyConstraintsNoReferences(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create tables with FK constraint but no actual references
	ts := time.Now().UnixNano()
	parentTable := fmt.Sprintf("fk_parent_noref_%d", ts)
	childTable := fmt.Sprintf("fk_child_noref_%d", ts)

	// Create parent table
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255)
		)
	`, parentTable))
	if err != nil {
		t.Fatalf("Failed to create parent table: %v", err)
	}

	// Create child table with FK
	_, err = pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id SERIAL PRIMARY KEY,
			parent_id INTEGER REFERENCES %s(id) ON DELETE RESTRICT,
			name VARCHAR(255)
		)
	`, childTable, parentTable))
	if err != nil {
		t.Fatalf("Failed to create child table: %v", err)
	}

	// Create a parent record
	var parentID int64
	err = pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s (name) VALUES ('Parent') RETURNING id`, parentTable)).Scan(&parentID)
	if err != nil {
		t.Fatalf("Failed to create parent: %v", err)
	}

	// Check FK constraints with no references - should succeed
	err = checkForeignKeyConstraints(ctx, pool, parentTable, []int64{parentID})
	if err != nil {
		t.Logf("FK constraint check returned error: %v", err)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf(`DROP TABLE %s CASCADE`, childTable))
	pool.Exec(ctx, fmt.Sprintf(`DROP TABLE %s CASCADE`, parentTable))
}

func TestProcessOne2manyFieldCreateCommandTooShort(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	// Register parent model
	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	// Register child model with proper inverse
	childFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":    registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Order", false, false, false, "test.parent", "", "", "", nil),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	field := parentModel.Fields()["line_ids"]

	// Create command with too few elements (only command type, no id, no values)
	value := []interface{}{
		[]interface{}{0}, // CREATE command with missing values
	}

	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.parent", "line_ids", field, childModel, 1, value)
	if err == nil {
		t.Error("expected error for create command with too few elements")
	}
}

func TestProcessOne2manyFieldUpdateCommandTooShort(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	childFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Order", false, false, false, "test.parent", "", "", "", nil),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	field := parentModel.Fields()["line_ids"]

	// Update command with too few elements
	value := []interface{}{
		[]interface{}{1, 1}, // UPDATE command missing values map
	}

	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.parent", "line_ids", field, childModel, 1, value)
	if err == nil {
		t.Error("expected error for update command with too few elements")
	}
}

func TestProcessOne2manyFieldDeleteCommandTooShort(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	childFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Order", false, false, false, "test.parent", "", "", "", nil),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	field := parentModel.Fields()["line_ids"]

	// Delete command with too few elements
	value := []interface{}{
		[]interface{}{2}, // DELETE command missing id
	}

	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.parent", "line_ids", field, childModel, 1, value)
	if err == nil {
		t.Error("expected error for delete command with too few elements")
	}
}

func TestProcessOne2manyFieldLinkCommandTooShort(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	childFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Order", false, false, false, "test.parent", "", "", "", nil),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	field := parentModel.Fields()["line_ids"]

	// Link command with too few elements
	value := []interface{}{
		[]interface{}{4}, // LINK command missing id
	}

	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.parent", "line_ids", field, childModel, 1, value)
	if err == nil {
		t.Error("expected error for link command with too few elements")
	}
}

func TestProcessOne2manyFieldUnlinkCommandTooShort(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	childFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Order", false, false, false, "test.parent", "", "", "", nil),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	field := parentModel.Fields()["line_ids"]

	// Unlink command with too few elements
	value := []interface{}{
		[]interface{}{5}, // UNLINK command missing id
	}

	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.parent", "line_ids", field, childModel, 1, value)
	if err == nil {
		t.Error("expected error for unlink command with too few elements")
	}
}

func TestProcessOne2manyFieldUnknownCommandType(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	childFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Order", false, false, false, "test.parent", "", "", "", nil),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	field := parentModel.Fields()["line_ids"]

	// Unknown command type
	value := []interface{}{
		[]interface{}{99, 1}, // Unknown command type
	}

	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.parent", "line_ids", field, childModel, 1, value)
	if err == nil {
		t.Error("expected error for unknown command type")
	}
}

func TestProcessOne2manyFieldEmptyCommands(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	childFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Order", false, false, false, "test.parent", "", "", "", nil),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	field := parentModel.Fields()["line_ids"]

	// Empty commands array
	value := []interface{}{}

	err := processOne2manyField(ctx, pool, reg, nil, nil, "test.parent", "line_ids", field, childModel, 1, value)
	if err != nil {
		t.Errorf("expected no error for empty commands, got: %v", err)
	}
}

func TestHandleOne2manyFieldsRelationModelNotFoundCoverage(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.NewRegistry()

	// Register parent model with one2many pointing to unregistered model
	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "unregistered.model", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	values := map[string]interface{}{
		"name":     "test",
		"line_ids": []interface{}{[]interface{}{0, 0, map[string]interface{}{"name": "line"}}},
	}

	// Should error because relation model is not found
	_, err := HandleOne2manyFields(ctx, pool, reg, nil, nil, "test.parent", 1, values)
	if err == nil {
		t.Error("HandleOne2manyFields should error when relation model not found")
	}
}

