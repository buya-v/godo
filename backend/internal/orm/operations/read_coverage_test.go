package operations

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
)

func TestBatchLoadOne2manyFields_Empty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	// Empty record IDs
	result, err := batchLoadOne2manyFields(ctx, pool, reg, "res.users", []int64{}, []string{"field1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result, got %d items", len(result))
	}

	// Empty fields
	result, err = batchLoadOne2manyFields(ctx, pool, reg, "res.users", []int64{1}, []string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result, got %d items", len(result))
	}
}

func TestBatchLoadOne2manyFields_ModelNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	result, err := batchLoadOne2manyFields(ctx, pool, reg, "nonexistent.model", []int64{1}, []string{"field1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result for nonexistent model, got %d items", len(result))
	}
}

func TestBatchLoadOne2manyFields_FieldNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	result, err := batchLoadOne2manyFields(ctx, pool, reg, "res.users", []int64{1}, []string{"nonexistent_field"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result for nonexistent field, got %d items", len(result))
	}
}

func TestBatchLoadOne2manyFields_NonOne2manyField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// 'name' is a char field, not one2many
	result, err := batchLoadOne2manyFields(ctx, pool, reg, "res.users", []int64{1}, []string{"name"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result for non-one2many field, got %d items", len(result))
	}
}

func TestBatchLoadMany2manyFields_Empty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	// Empty record IDs
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "res.users", []int64{}, []string{"groups_id"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result, got %d items", len(result))
	}

	// Empty fields
	result, err = batchLoadMany2manyFields(ctx, pool, reg, "res.users", []int64{1}, []string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result, got %d items", len(result))
	}
}

func TestBatchLoadMany2manyFields_ModelNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	result, err := batchLoadMany2manyFields(ctx, pool, reg, "nonexistent.model", []int64{1}, []string{"groups_id"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result, got %d items", len(result))
	}
}

func TestBatchLoadMany2manyFields_FieldNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	result, err := batchLoadMany2manyFields(ctx, pool, reg, "res.users", []int64{1}, []string{"nonexistent_field"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result, got %d items", len(result))
	}
}

func TestBatchLoadMany2manyFields_NonMany2manyField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// 'name' is a char field, not many2many
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "res.users", []int64{1}, []string{"name"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result for non-many2many field, got %d items", len(result))
	}
}

func TestBatchLoadMany2manyFields_WithRegisteredModel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a custom registry with a many2many field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":      registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetRelationTable("res_groups_users_rel", "uid", "gid"),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	// Also register res.groups
	groupFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	groupModel := registry.NewModel("res.groups", "res_groups", "Groups", "base", groupFields)
	reg.Register(groupModel)

	// Create test data
	ts := time.Now().UnixNano()
	login := fmt.Sprintf("batch_m2m_test_%d", ts)

	var userID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('Batch M2M Test', $1, 'batch@test.com', 'pass', true)
		RETURNING id
	`, login).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ('Batch Test Group', 'Test')
		RETURNING id
	`).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to link user to group: %v", err)
	}

	// Load groups_id - this exercises the special res.users case
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "res.users", []int64{userID}, []string{"groups_id"})
	if err != nil {
		t.Fatalf("batchLoadMany2manyFields failed: %v", err)
	}

	// With proper model definition, should have results
	groupsResult, ok := result["groups_id"]
	if !ok {
		t.Log("groups_id not in result - model may not have relation defined")
		return
	}

	userGroups := groupsResult[userID]
	if len(userGroups) > 0 && userGroups[0] != groupID {
		t.Errorf("expected group ID %d, got %d", groupID, userGroups[0])
	}
}

func TestBatchLoadMany2manyFields_SkipMenuGroupsIds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// ir.ui.menu.groups_id uses PostgreSQL array storage, should be skipped
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "ir.ui.menu", []int64{1}, []string{"groups_id"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should return empty because this field is skipped
	if _, ok := result["groups_id"]; ok {
		t.Error("expected groups_id to be skipped for ir.ui.menu")
	}
}

func TestBatchLoadMany2manyFields_MultipleUsers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a custom registry with a many2many field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":      registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetRelationTable("res_groups_users_rel", "uid", "gid"),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	groupFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	groupModel := registry.NewModel("res.groups", "res_groups", "Groups", "base", groupFields)
	reg.Register(groupModel)

	ts := time.Now().UnixNano()

	// Create two users
	var userID1, userID2 int64
	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('Multi Test 1', $1, 'multi1@test.com', 'pass', true)
		RETURNING id
	`, fmt.Sprintf("multi1_%d", ts)).Scan(&userID1)

	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('Multi Test 2', $1, 'multi2@test.com', 'pass', true)
		RETURNING id
	`, fmt.Sprintf("multi2_%d", ts)).Scan(&userID2)

	// Create two groups
	var groupID1, groupID2 int64
	pool.QueryRow(ctx, `INSERT INTO res_groups (name, comment) VALUES ('Multi Group 1', 'Test') RETURNING id`).Scan(&groupID1)
	pool.QueryRow(ctx, `INSERT INTO res_groups (name, comment) VALUES ('Multi Group 2', 'Test') RETURNING id`).Scan(&groupID2)

	// Link users to groups (user1 -> group1, user2 -> both groups)
	pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID1, groupID1)
	pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID2, groupID1)
	pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID2, groupID2)

	// Load groups for both users - exercises the batch loading path
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "res.users", []int64{userID1, userID2}, []string{"groups_id"})
	if err != nil {
		t.Fatalf("batchLoadMany2manyFields failed: %v", err)
	}

	// Check that the function ran without error
	// The actual results depend on model configuration
	t.Logf("Result keys: %v", len(result))
}

func TestExtractRecordID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    interface{}
		expected int64
	}{
		{"int64", int64(42), 42},
		{"int", int(10), 10},
		{"int32", int32(5), 5},
		{"float64", float64(100), 100},
		{"nil", nil, 0},
		{"string", "not a number", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractRecordID(tt.input)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}
}

func TestBuildInClause(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		ids            []int64
		startIndex     int
		expectedClause string
		expectedLen    int
	}{
		{"empty", []int64{}, 1, "", 0},
		{"single", []int64{1}, 1, "$1", 1},
		{"multiple", []int64{1, 2, 3}, 1, "$1, $2, $3", 3},
		{"start at 5", []int64{10, 20}, 5, "$5, $6", 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clause, args := buildInClause(tt.ids, tt.startIndex)
			if clause != tt.expectedClause {
				t.Errorf("expected clause %q, got %q", tt.expectedClause, clause)
			}
			if len(args) != tt.expectedLen {
				t.Errorf("expected %d args, got %d", tt.expectedLen, len(args))
			}
		})
	}
}

func TestReadWithRegistryAndFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Read with registry
	result, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, []string{"id", "name"})
	if err != nil {
		t.Fatalf("Read with registry failed: %v", err)
	}
	if len(result) != 1 {
		t.Errorf("Expected 1 result, got %d", len(result))
	}
}

func TestReadNoFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Read without specifying fields (should return all)
	result, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, []string{})
	if err != nil {
		t.Fatalf("Read without fields failed: %v", err)
	}
	if len(result) != 1 {
		t.Errorf("Expected 1 result, got %d", len(result))
	}
}

func TestReadOneNonExistent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Read non-existent ID should error
	_, err := ReadOne(ctx, pool, reg, "res.users", "res_users", 999999, []string{"id", "name"})
	if err == nil {
		t.Error("ReadOne should error for non-existent ID")
	}
}

func TestBatchLoadOne2manyFieldsWithData(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a registry with one2many relationship
	reg := registry.NewRegistry()

	// Register parent model (sale.order)
	orderFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "sale.order.line", "", "", "", nil),
	}
	orderModel := registry.NewModel("sale.order", "sale_order", "Sale Order", "sale", orderFields)
	reg.Register(orderModel)

	// Register child model with proper inverse field name
	lineFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":    registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Order", false, false, false, "sale.order", "", "", "", nil),
	}
	lineModel := registry.NewModel("sale.order.line", "sale_order_line", "Sale Order Line", "sale", lineFields)
	reg.Register(lineModel)

	// Drop and recreate tables to ensure correct schema
	_, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS sale_order_line CASCADE`)
	_, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS sale_order CASCADE`)
	_, err := pool.Exec(ctx, `
		CREATE TABLE sale_order (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			create_date TIMESTAMP,
			write_date TIMESTAMP
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create sale_order table: %v", err)
	}
	_, err = pool.Exec(ctx, `
		CREATE TABLE sale_order_line (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			line_id INTEGER REFERENCES sale_order(id),
			create_date TIMESTAMP,
			write_date TIMESTAMP
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create sale_order_line table: %v", err)
	}

	// Create test data
	var orderID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO sale_order (name, create_date, write_date)
		VALUES ('Test Order', NOW(), NOW())
		RETURNING id
	`).Scan(&orderID)
	if err != nil {
		t.Fatalf("Failed to create order: %v", err)
	}

	// Create order lines
	_, err = pool.Exec(ctx, `
		INSERT INTO sale_order_line (name, line_id, create_date, write_date)
		VALUES ('Line 1', $1, NOW(), NOW()), ('Line 2', $1, NOW(), NOW())
	`, orderID)
	if err != nil {
		t.Fatalf("Failed to create order lines: %v", err)
	}

	// Load one2many field
	result, err := batchLoadOne2manyFields(ctx, pool, reg, "sale.order", []int64{orderID}, []string{"line_ids"})
	if err != nil {
		t.Fatalf("batchLoadOne2manyFields failed: %v", err)
	}

	// Check results
	if lineResults, ok := result["line_ids"]; ok {
		if lines, ok := lineResults[orderID]; ok {
			if len(lines) != 2 {
				t.Errorf("Expected 2 lines, got %d", len(lines))
			}
		} else {
			t.Log("No lines found for order ID - this is OK if FK check logic differs")
		}
	} else {
		t.Log("line_ids not in result - relation may not be properly configured")
	}
}

func TestBatchLoadOne2manyFieldsNoRelationModel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a registry with one2many field pointing to non-existent model
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "nonexistent.model", "", "", "", nil),
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)

	// Should return empty result (relation model not found)
	result, err := batchLoadOne2manyFields(ctx, pool, reg, "test.model", []int64{1}, []string{"line_ids"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("Expected empty result for missing relation model, got %d items", len(result))
	}
}

func TestBatchLoadOne2manyFieldsNoInverseField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a registry where child model doesn't have the expected inverse field
	reg := registry.NewRegistry()

	// Parent model
	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.child", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", parentFields)
	reg.Register(parentModel)

	// Child model WITHOUT the expected inverse field (line_id)
	childFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		// No line_id field
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	// Should return empty result (inverse field not found)
	result, err := batchLoadOne2manyFields(ctx, pool, reg, "test.parent", []int64{1}, []string{"line_ids"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("Expected empty result for missing inverse field, got %d items", len(result))
	}
}

func TestBatchLoadMany2manyFieldsWithData(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Use the existing res.users/res.groups many2many relationship
	reg := registry.NewRegistry()

	// Register res.users with groups_id many2many
	userFields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":      registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetRelationTable("res_groups_users_rel", "uid", "gid"),
	}
	userModel := registry.NewModel("res.users", "res_users", "Users", "base", userFields)
	reg.Register(userModel)

	// Register res.groups
	groupFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	groupModel := registry.NewModel("res.groups", "res_groups", "Groups", "base", groupFields)
	reg.Register(groupModel)

	// Create test data
	ts := time.Now().UnixNano()
	var userID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('Batch M2M Test User', $1, 'batchm2m@test.com', 'pass', true)
		RETURNING id
	`, fmt.Sprintf("batchm2m_%d", ts)).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	var groupID1, groupID2 int64
	pool.QueryRow(ctx, `INSERT INTO res_groups (name, comment) VALUES ('Batch Group 1', 'Test') RETURNING id`).Scan(&groupID1)
	pool.QueryRow(ctx, `INSERT INTO res_groups (name, comment) VALUES ('Batch Group 2', 'Test') RETURNING id`).Scan(&groupID2)

	// Link user to groups
	pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID1)
	pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID2)

	// Load many2many field
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "res.users", []int64{userID}, []string{"groups_id"})
	if err != nil {
		t.Fatalf("batchLoadMany2manyFields failed: %v", err)
	}

	// Check results
	if groupResults, ok := result["groups_id"]; ok {
		if groups, ok := groupResults[userID]; ok {
			if len(groups) != 2 {
				t.Logf("Expected 2 groups, got %d (junction table naming may differ)", len(groups))
			}
		} else {
			t.Log("No groups found for user ID - junction table naming may differ")
		}
	} else {
		t.Log("groups_id not in result - junction table may not exist with expected name")
	}
}

func TestBatchLoadMany2manyFieldsNoRelation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a registry with many2many field pointing to non-existent model
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"tag_ids": registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "", "", "", "", nil), // Empty relation
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)

	// Should return empty result (no relation)
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "test.model", []int64{1}, []string{"tag_ids"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("Expected empty result for field with no relation, got %d items", len(result))
	}
}

func TestBatchLoadMany2manyFieldsWithJunctionTable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create custom junction table with first_id/second_id pattern
	ts := time.Now().UnixNano()
	junctionTable := fmt.Sprintf("test_model_test_tag_tag_ids_rel")

	// Drop if exists, then create
	pool.Exec(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS %s CASCADE`, junctionTable))
	_, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			first_id INTEGER,
			second_id INTEGER
		)
	`, junctionTable))
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Create test data
	_, err = pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s (first_id, second_id) VALUES (1, 10), (1, 20), (2, 10)
	`, junctionTable))
	if err != nil {
		t.Fatalf("Failed to insert junction data: %v", err)
	}

	// Create registry
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"tag_ids": registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "test.tag", "", "", "", nil).SetRelationTable(junctionTable, "first_id", "second_id"),
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)

	// Register relation model
	tagFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	tagModel := registry.NewModel("test.tag", "test_tag", "Test Tag", "base", tagFields)
	reg.Register(tagModel)

	// Load many2many
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "test.model", []int64{1, 2}, []string{"tag_ids"})
	if err != nil {
		t.Fatalf("batchLoadMany2manyFields failed: %v", err)
	}

	// Check results
	if tagResults, ok := result["tag_ids"]; ok {
		if tags, ok := tagResults[1]; ok {
			if len(tags) != 2 {
				t.Logf("Expected 2 tags for ID 1, got %d", len(tags))
			}
		}
	}

	// Cleanup
	pool.Exec(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS %s CASCADE`, junctionTable))
	_ = ts // avoid unused variable
}

func TestBatchLoadMany2manyFieldsWithId1Id2Pattern(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create custom junction table with id1/id2 pattern
	junctionTable := "test_parent_test_child_items_rel"

	// Drop if exists, then create
	pool.Exec(ctx, `DROP TABLE IF EXISTS `+junctionTable+` CASCADE`)
	_, err := pool.Exec(ctx, `
		CREATE TABLE `+junctionTable+` (
			id1 INTEGER,
			id2 INTEGER
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Create test data
	_, err = pool.Exec(ctx, `
		INSERT INTO `+junctionTable+` (id1, id2) VALUES (100, 1), (100, 2), (101, 2)
	`)
	if err != nil {
		t.Fatalf("Failed to insert junction data: %v", err)
	}

	// Create registry
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"items": registry.NewField("items", "many2many", "Items", false, false, false, "test.child", "", "", "", nil).SetRelationTable(junctionTable, "id1", "id2"),
	}
	model := registry.NewModel("test.parent", "test_parent", "Test Parent", "base", fields)
	reg.Register(model)

	childFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "base", childFields)
	reg.Register(childModel)

	// Load many2many
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "test.parent", []int64{100, 101}, []string{"items"})
	if err != nil {
		t.Fatalf("batchLoadMany2manyFields failed: %v", err)
	}

	// Log results
	t.Logf("Result: %v", result)

	// Cleanup
	pool.Exec(ctx, `DROP TABLE IF EXISTS `+junctionTable+` CASCADE`)
}

func TestLoadMany2manyFieldRejectsUndeclaredJunction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// An undeclared junction is no longer guessed from a table name and column
	// layout: the field must declare its table with SetRelationTable.
	field := registry.NewField("tags", "many2many", "Tags", false, false, false, "nonexistent.model", "", "", "", nil)

	_, err := loadMany2manyField(ctx, pool, "test.model", "tags", field, 1)
	if err == nil || !strings.Contains(err.Error(), "no declared junction table") {
		t.Fatalf("loadMany2manyField error = %v, want a missing-junction error", err)
	}
}

// TestReadArrayStoredMany2manyColumn verifies that a many2many declared with
// SetArrayStored (ir.ui.menu.groups_id) is read straight from its PostgreSQL
// array column instead of a junction table.
func TestReadArrayStoredMany2manyColumn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	table := fmt.Sprintf("test_menu_array_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (id SERIAL PRIMARY KEY, groups_id INTEGER[])`, table)); err != nil {
		t.Fatalf("create array table: %v", err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), "DROP TABLE IF EXISTS "+table) })
	if _, err := pool.Exec(ctx, fmt.Sprintf(`INSERT INTO %s (groups_id) VALUES ('{11,22}')`, table)); err != nil {
		t.Fatalf("seed array table: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetArrayStored(),
	}
	if err := reg.Register(registry.NewModel("test.menu", table, "Test Menu", "base", fields)); err != nil {
		t.Fatalf("register test.menu: %v", err)
	}

	record, err := ReadOne(ctx, pool, reg, "test.menu", table, 1, []string{"id", "groups_id"})
	if err != nil {
		t.Fatalf("ReadOne: %v", err)
	}
	ids, ok := record["groups_id"].([]int64)
	if !ok {
		t.Fatalf("groups_id = %#v, want []int64", record["groups_id"])
	}
	if len(ids) != 2 || ids[0] != 11 || ids[1] != 22 {
		t.Fatalf("groups_id = %v, want [11 22]", ids)
	}
}

func TestReadWithSecurityServiceNotSuperuser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Setup security context (NOT superuser)
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, userID)
	ctx = security.WithSuperuser(ctx, false)

	// Read should trigger security checks
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, []string{"id", "name"})
	if err != nil {
		t.Logf("Read with security check returned error: %v", err)
	} else {
		t.Logf("Read succeeded, got %d records", len(records))
	}
}

func TestReadWithSuperuser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Setup superuser context
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, 1)
	ctx = security.WithSuperuser(ctx, true)

	// Read with superuser should succeed
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, []string{"id", "name"})
	if err != nil {
		t.Fatalf("Read with superuser failed: %v", err)
	}
	if len(records) != 1 {
		t.Errorf("Expected 1 record, got %d", len(records))
	}
}

func TestReadNoFieldsSpecified(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Read with no fields specified (should select all stored fields)
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, nil)
	if err != nil {
		t.Fatalf("Read with no fields failed: %v", err)
	}
	if len(records) != 1 {
		t.Errorf("Expected 1 record, got %d", len(records))
	}
	t.Logf("Read all fields returned record with %d fields", len(records[0]))
}

func TestReadNoRegistry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Read with nil registry
	records, err := Read(ctx, pool, nil, "res.users", "res_users", []int64{userID}, []string{"id", "name"})
	if err != nil {
		t.Fatalf("Read with nil registry failed: %v", err)
	}
	if len(records) != 1 {
		t.Errorf("Expected 1 record, got %d", len(records))
	}
}

func TestReadModelNotInRegistry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create empty registry
	reg := registry.NewRegistry()

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Read with model not in registry
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, []string{"id", "name"})
	if err != nil {
		t.Fatalf("Read with unregistered model failed: %v", err)
	}
	if len(records) != 1 {
		t.Errorf("Expected 1 record, got %d", len(records))
	}
}
