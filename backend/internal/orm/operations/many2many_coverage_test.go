package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

func TestParseMany2manyCommandsInvalidNested(t *testing.T) {
	t.Parallel()
	value := []interface{}{"not an array"}
	if _, ok := parseMany2manyCommands(value); ok {
		t.Error("parseMany2manyCommands should return false for invalid nested structure")
	}
}

func TestParseMany2manyCommandsValidCommands(t *testing.T) {
	t.Parallel()
	value := []interface{}{
		[]interface{}{4, 1}, // LINK
		[]interface{}{3, 2}, // UNLINK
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

// declaredTestModel registers test.model.tag_ids with a declared junction table
// and the related test.tag model.
func declaredTestModel(t *testing.T, table string) (*registry.Registry, *registry.Field) {
	t.Helper()
	reg := registry.NewRegistry()
	field := registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "test.tag", "", "", "", nil).
		SetRelationTable(table, "first_id", "second_id")
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"tag_ids": field,
	}
	if err := reg.Register(registry.NewModel("test.model", "test_model", "Test Model", "base", fields)); err != nil {
		t.Fatalf("register test.model: %v", err)
	}
	tagFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("test.tag", "test_tag", "Test Tag", "base", tagFields)); err != nil {
		t.Fatalf("register test.tag: %v", err)
	}
	return reg, field
}

func TestProcessMany2manyFieldLinkCommand(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	junctionTable := fmt.Sprintf("test_m2m_link_%d", time.Now().UnixNano())
	reg, field := declaredTestModel(t, junctionTable)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (first_id INTEGER, second_id INTEGER, UNIQUE(first_id, second_id))`, junctionTable)); err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE %s", junctionTable)) })

	if err := processMany2manyField(ctx, pool, reg, "test.model", "test_model", "tag_ids", field, int64(1), []interface{}{[]interface{}{4, 10}}); err != nil {
		t.Fatalf("processMany2manyField LINK: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE first_id = 1 AND second_id = 10", junctionTable)).Scan(&count); err != nil {
		t.Fatalf("count links: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 relation, got %d", count)
	}
}

func TestProcessMany2manyFieldUnlinkCommand(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	junctionTable := fmt.Sprintf("test_m2m_unlink_%d", time.Now().UnixNano())
	reg, field := declaredTestModel(t, junctionTable)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (first_id INTEGER, second_id INTEGER)`, junctionTable)); err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf("INSERT INTO %s VALUES (1, 10)", junctionTable)); err != nil {
		t.Fatalf("Failed to seed junction table: %v", err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE %s", junctionTable)) })

	if err := processMany2manyField(ctx, pool, reg, "test.model", "test_model", "tag_ids", field, int64(1), []interface{}{[]interface{}{3, 10}}); err != nil {
		t.Fatalf("processMany2manyField UNLINK: %v", err)
	}

	var count int
	pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE first_id = 1 AND second_id = 10", junctionTable)).Scan(&count)
	if count != 0 {
		t.Errorf("Expected 0 relations after unlink, got %d", count)
	}
}

func TestProcessMany2manyFieldReplaceCommand(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	junctionTable := fmt.Sprintf("test_m2m_replace_%d", time.Now().UnixNano())
	reg, field := declaredTestModel(t, junctionTable)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (first_id INTEGER, second_id INTEGER, UNIQUE(first_id, second_id))`, junctionTable)); err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE %s", junctionTable)) })

	if err := processMany2manyField(ctx, pool, reg, "test.model", "test_model", "tag_ids", field, int64(1), []interface{}{[]interface{}{6, 0, []interface{}{int64(100), int64(200)}}}); err != nil {
		t.Fatalf("processMany2manyField REPLACE: %v", err)
	}

	rows, err := pool.Query(ctx, fmt.Sprintf("SELECT second_id FROM %s WHERE first_id = 1 ORDER BY second_id", junctionTable))
	if err != nil {
		t.Fatalf("query replaced links: %v", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	if len(ids) != 2 || ids[0] != 100 || ids[1] != 200 {
		t.Errorf("Expected relations to [100, 200], got %v", ids)
	}
}

func TestProcessMany2manyFieldUndeclaredJunction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	reg := registry.NewRegistry()
	field := registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "test.tag", "", "", "", nil)
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"tag_ids": field,
	}
	reg.Register(registry.NewModel("test.model", "test_model", "Test Model", "base", fields))
	reg.Register(registry.NewModel("test.tag", "test_tag", "Test Tag", "base", map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}))

	err := processMany2manyField(ctx, nil, reg, "test.model", "test_model", "tag_ids", field, int64(1), []interface{}{[]interface{}{4, 10}})
	if err == nil {
		t.Fatal("Expected an undeclared many2many junction to be an error")
	}
}

func TestProcessMany2manyFieldNoRelationCoverage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	reg := registry.NewRegistry()
	field := registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "", "", "", "", nil)
	err := processMany2manyField(ctx, nil, reg, "test.model", "test_model", "tag_ids", field, int64(1), []interface{}{})
	if err == nil {
		t.Error("Expected error for field with no relation")
	}
}

func TestProcessMany2manyFieldInvalidCommand(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	junctionTable := fmt.Sprintf("test_m2m_invalid_%d", time.Now().UnixNano())
	reg, field := declaredTestModel(t, junctionTable)

	err := processMany2manyField(ctx, pool, reg, "test.model", "test_model", "tag_ids", field, int64(1), "invalid")
	if err == nil {
		t.Error("Expected error for invalid value format")
	}
}

func TestParseMany2manyCommandsSimpleIDArray(t *testing.T) {
	t.Parallel()
	value := []interface{}{"not_id", "another_not_id"}
	if commands, ok := parseMany2manyCommands(value); ok {
		t.Logf("parseMany2manyCommands converted to: %v", commands)
	}
}

func TestParseMany2manyCommandsInt64IDArray(t *testing.T) {
	t.Parallel()
	value := []interface{}{int64(1), int64(2), int64(3)}
	if commands, ok := parseMany2manyCommands(value); !ok {
		t.Log("parseMany2manyCommands returned false for int64 array")
	} else {
		t.Logf("parseMany2manyCommands converted to: %v", commands)
	}
}

func TestParseMany2manyCommandsFloat64IDArray(t *testing.T) {
	t.Parallel()
	value := []interface{}{float64(1), float64(2), float64(3)}
	if commands, ok := parseMany2manyCommands(value); !ok {
		t.Log("parseMany2manyCommands returned false for float64 array")
	} else {
		t.Logf("parseMany2manyCommands converted to: %v", commands)
	}
}
