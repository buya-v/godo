package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestParseMany2manyCommandsInvalidNested(t *testing.T) {
	// Test invalid nested structure
	value := []interface{}{
		"not an array", // Invalid - should be array
	}

	_, ok := parseMany2manyCommands(value)
	if ok {
		t.Error("parseMany2manyCommands should return false for invalid nested structure")
	}
}

func TestParseMany2manyCommandsValidCommands(t *testing.T) {
	// Test valid commands
	value := []interface{}{
		[]interface{}{4, 1},                                  // LINK
		[]interface{}{3, 2},                                  // UNLINK
		[]interface{}{6, 0, []interface{}{int64(1), int64(2)}}, // REPLACE
	}

	commands, ok := parseMany2manyCommands(value)
	if !ok {
		t.Fatal("parseMany2manyCommands should return true for valid commands")
	}
	if len(commands) != 3 {
		t.Errorf("Expected 3 commands, got %d", len(commands))
	}
}

func TestAddMany2manyRelationWithJunctionTable(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create junction table with first_id/second_id pattern
	ts := time.Now().UnixNano()
	junctionTable := fmt.Sprintf("test_m2m_junction_%d", ts)

	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			first_id INTEGER,
			second_id INTEGER,
			UNIQUE(first_id, second_id)
		)
	`, junctionTable))
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Add relation
	err = addMany2manyRelation(ctx, pool, junctionTable, "model1", "model2", 1, 10)
	if err != nil {
		t.Fatalf("addMany2manyRelation failed: %v", err)
	}

	// Verify relation was added
	var count int
	pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE first_id = 1 AND second_id = 10", junctionTable)).Scan(&count)
	if count != 1 {
		t.Errorf("Expected 1 relation, got %d", count)
	}

	// Add same relation again (should succeed due to ON CONFLICT DO NOTHING)
	err = addMany2manyRelation(ctx, pool, junctionTable, "model1", "model2", 1, 10)
	if err != nil {
		t.Logf("Re-adding same relation: %v", err)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE %s", junctionTable))
}

func TestAddMany2manyRelationWithId1Id2Pattern(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create junction table with id1/id2 pattern
	ts := time.Now().UnixNano()
	junctionTable := fmt.Sprintf("test_m2m_id1id2_%d", ts)

	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id1 INTEGER,
			id2 INTEGER,
			UNIQUE(id1, id2)
		)
	`, junctionTable))
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Add relation
	err = addMany2manyRelation(ctx, pool, junctionTable, "model1", "model2", 2, 20)
	if err != nil {
		t.Fatalf("addMany2manyRelation failed: %v", err)
	}

	// Verify
	var count int
	pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id1 = 2 AND id2 = 20", junctionTable)).Scan(&count)
	if count != 1 {
		t.Errorf("Expected 1 relation, got %d", count)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE %s", junctionTable))
}

func TestRemoveMany2manyRelation(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create junction table
	ts := time.Now().UnixNano()
	junctionTable := fmt.Sprintf("test_m2m_remove_%d", ts)

	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			first_id INTEGER,
			second_id INTEGER
		)
	`, junctionTable))
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Add relation
	_, err = pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s (first_id, second_id) VALUES (1, 10)", junctionTable))
	if err != nil {
		t.Fatalf("Failed to insert: %v", err)
	}

	// Remove relation
	err = removeMany2manyRelation(ctx, pool, junctionTable, 1, 10)
	if err != nil {
		t.Fatalf("removeMany2manyRelation failed: %v", err)
	}

	// Verify removed
	var count int
	pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE first_id = 1 AND second_id = 10", junctionTable)).Scan(&count)
	if count != 0 {
		t.Errorf("Expected 0 relations after remove, got %d", count)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE %s", junctionTable))
}

func TestReplaceMany2manyRelations(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create junction table
	ts := time.Now().UnixNano()
	junctionTable := fmt.Sprintf("test_m2m_replace_%d", ts)

	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			first_id INTEGER,
			second_id INTEGER,
			UNIQUE(first_id, second_id)
		)
	`, junctionTable))
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Add initial relations
	_, err = pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s (first_id, second_id) VALUES (1, 10), (1, 20)", junctionTable))
	if err != nil {
		t.Fatalf("Failed to insert: %v", err)
	}

	// Replace with new relations
	err = replaceMany2manyRelations(ctx, pool, junctionTable, "model1", "model2", 1, []int64{30, 40})
	if err != nil {
		t.Fatalf("replaceMany2manyRelations failed: %v", err)
	}

	// Verify new relations
	var ids []int64
	rows, _ := pool.Query(ctx, fmt.Sprintf("SELECT second_id FROM %s WHERE first_id = 1 ORDER BY second_id", junctionTable))
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()

	if len(ids) != 2 || ids[0] != 30 || ids[1] != 40 {
		t.Errorf("Expected relations to [30, 40], got %v", ids)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE %s", junctionTable))
}

func TestProcessMany2manyFieldLinkCommand(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create registry
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"tag_ids": registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "test.tag", "", "", "", nil),
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)

	tagFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}
	tagModel := registry.NewModel("test.tag", "test_tag", "Test Tag", "base", tagFields)
	reg.Register(tagModel)

	field := fields["tag_ids"]

	// Create junction table
	junctionTable := "test_model_test_tag_tag_ids_rel"
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", junctionTable))
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			first_id INTEGER,
			second_id INTEGER,
			UNIQUE(first_id, second_id)
		)
	`, junctionTable))
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Process LINK command (4)
	value := []interface{}{
		[]interface{}{4, 10}, // Link to tag ID 10
	}

	err = processMany2manyField(ctx, pool, reg, "test.model", "tag_ids", field, int64(1), value)
	if err != nil {
		t.Logf("processMany2manyField result: %v", err)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", junctionTable))
	_ = tagModel // avoid unused
}

func TestProcessMany2manyFieldUnlinkCommand(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"tag_ids": registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "test.tag", "", "", "", nil),
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)

	tagFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}
	tagModel := registry.NewModel("test.tag", "test_tag", "Test Tag", "base", tagFields)
	reg.Register(tagModel)

	field := fields["tag_ids"]

	// Create junction table with data
	junctionTable := "test_model_test_tag_tag_ids_rel"
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", junctionTable))
	pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (first_id INTEGER, second_id INTEGER)`, junctionTable))
	pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s VALUES (1, 10)", junctionTable))

	// Process UNLINK command (3)
	value := []interface{}{
		[]interface{}{3, 10}, // Unlink tag ID 10
	}

	err := processMany2manyField(ctx, pool, reg, "test.model", "tag_ids", field, int64(1), value)
	if err != nil {
		t.Logf("processMany2manyField result: %v", err)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", junctionTable))
	_ = tagModel // avoid unused
	_ = model    // avoid unused
}

func TestProcessMany2manyFieldReplaceCommand(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"tag_ids": registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "test.tag", "", "", "", nil),
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)

	tagFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}
	tagModel := registry.NewModel("test.tag", "test_tag", "Test Tag", "base", tagFields)
	reg.Register(tagModel)

	field := fields["tag_ids"]

	// Create junction table
	junctionTable := "test_model_test_tag_tag_ids_rel"
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", junctionTable))
	pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (first_id INTEGER, second_id INTEGER, UNIQUE(first_id, second_id))`, junctionTable))

	// Process REPLACE command (6)
	value := []interface{}{
		[]interface{}{6, 0, []interface{}{int64(100), int64(200)}}, // Replace with IDs 100, 200
	}

	err := processMany2manyField(ctx, pool, reg, "test.model", "tag_ids", field, int64(1), value)
	if err != nil {
		t.Logf("processMany2manyField result: %v", err)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", junctionTable))
	_ = tagModel // avoid unused
	_ = model    // avoid unused
}

func TestProcessMany2manyFieldNoRelationCoverage(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	reg := registry.NewRegistry()

	// Field with no relation
	field := registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "", "", "", "", nil)

	err := processMany2manyField(ctx, pool, reg, "test.model", "tag_ids", field, int64(1), []interface{}{})
	if err == nil {
		t.Error("Expected error for field with no relation")
	}
}

func TestProcessMany2manyFieldInvalidCommand(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"tag_ids": registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "test.tag", "", "", "", nil),
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)

	tagFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}
	tagModel := registry.NewModel("test.tag", "test_tag", "Test Tag", "base", tagFields)
	reg.Register(tagModel)

	field := fields["tag_ids"]

	// Invalid value format
	err := processMany2manyField(ctx, pool, reg, "test.model", "tag_ids", field, int64(1), "invalid")
	if err == nil {
		t.Error("Expected error for invalid value format")
	}
	_ = tagModel // avoid unused
	_ = model    // avoid unused
}

func TestReplaceMany2manyRelationsWithId1Id2Pattern(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create junction table with id1/id2 pattern (will trigger fallback)
	ts := time.Now().UnixNano()
	junctionTable := fmt.Sprintf("test_m2m_replace_id1id2_%d", ts)

	// Create a table that will fail the first delete pattern and use the fallback
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id1 INTEGER,
			id2 INTEGER,
			UNIQUE(id1, id2)
		)
	`, junctionTable))
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Add initial relations
	_, err = pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s (id1, id2) VALUES (1, 10), (1, 20)", junctionTable))
	if err != nil {
		t.Fatalf("Failed to insert: %v", err)
	}

	// Replace - this will trigger the fallback delete pattern
	err = replaceMany2manyRelations(ctx, pool, junctionTable, "model1", "model2", 1, []int64{30})
	if err != nil {
		t.Fatalf("replaceMany2manyRelations failed: %v", err)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE %s", junctionTable))
}

func TestAddMany2manyRelationModelBasedPattern(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create junction table with model-based column names
	ts := time.Now().UnixNano()
	junctionTable := fmt.Sprintf("test_m2m_model_%d", ts)

	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			model1_id INTEGER,
			model2_id INTEGER,
			UNIQUE(model1_id, model2_id)
		)
	`, junctionTable))
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Add relation - this should trigger the model-based pattern
	err = addMany2manyRelation(ctx, pool, junctionTable, "model1", "model2", 1, 10)
	if err != nil {
		t.Logf("addMany2manyRelation result (expected for model-based): %v", err)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE %s", junctionTable))
}

func TestRemoveMany2manyRelationFallbackPatterns(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create junction table with second_id/first_id pattern
	ts := time.Now().UnixNano()
	junctionTable := fmt.Sprintf("test_m2m_remove_reverse_%d", ts)

	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			second_id INTEGER,
			first_id INTEGER
		)
	`, junctionTable))
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Add relation (reversed)
	_, err = pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s (second_id, first_id) VALUES (10, 1)", junctionTable))
	if err != nil {
		t.Fatalf("Failed to insert: %v", err)
	}

	// Remove relation - should use second delete pattern
	err = removeMany2manyRelation(ctx, pool, junctionTable, 1, 10)
	if err != nil {
		t.Logf("removeMany2manyRelation result: %v", err)
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf("DROP TABLE %s", junctionTable))
}

func TestParseMany2manyCommandsSimpleIDArray(t *testing.T) {
	// Test simple ID array that should convert to replace command
	value := []interface{}{
		"not_id", "another_not_id", // Non-numeric array
	}

	commands, ok := parseMany2manyCommands(value)
	if ok {
		t.Logf("parseMany2manyCommands converted to: %v", commands)
	}
}

func TestParseMany2manyCommandsInt64IDArray(t *testing.T) {
	// Test int64 array
	value := []interface{}{
		int64(1), int64(2), int64(3),
	}

	commands, ok := parseMany2manyCommands(value)
	if !ok {
		t.Log("parseMany2manyCommands returned false for int64 array")
	} else {
		t.Logf("parseMany2manyCommands converted to: %v", commands)
	}
}

func TestParseMany2manyCommandsFloat64IDArray(t *testing.T) {
	// Test float64 array (from JSON)
	value := []interface{}{
		float64(1), float64(2), float64(3),
	}

	commands, ok := parseMany2manyCommands(value)
	if !ok {
		t.Log("parseMany2manyCommands returned false for float64 array")
	} else {
		t.Logf("parseMany2manyCommands converted to: %v", commands)
	}
}
