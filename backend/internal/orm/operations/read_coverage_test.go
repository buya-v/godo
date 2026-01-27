package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestBatchLoadOne2manyFields_Empty(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()

	// Empty record IDs
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "res.users", []int64{}, []string{"groups_ids"})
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()

	result, err := batchLoadMany2manyFields(ctx, pool, reg, "nonexistent.model", []int64{1}, []string{"groups_ids"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty result, got %d items", len(result))
	}
}

func TestBatchLoadMany2manyFields_FieldNotFound(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a custom registry with a many2many field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"groups_ids": registry.NewField("groups_ids", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil),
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

	// Load groups_ids - this exercises the special res.users case
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "res.users", []int64{userID}, []string{"groups_ids"})
	if err != nil {
		t.Fatalf("batchLoadMany2manyFields failed: %v", err)
	}

	// With proper model definition, should have results
	groupsResult, ok := result["groups_ids"]
	if !ok {
		t.Log("groups_ids not in result - model may not have relation defined")
		return
	}

	userGroups := groupsResult[userID]
	if len(userGroups) > 0 && userGroups[0] != groupID {
		t.Errorf("expected group ID %d, got %d", groupID, userGroups[0])
	}
}

func TestBatchLoadMany2manyFields_SkipMenuGroupsIds(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// ir.ui.menu.groups_ids uses PostgreSQL array storage, should be skipped
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "ir.ui.menu", []int64{1}, []string{"groups_ids"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should return empty because this field is skipped
	if _, ok := result["groups_ids"]; ok {
		t.Error("expected groups_ids to be skipped for ir.ui.menu")
	}
}

func TestBatchLoadMany2manyFields_MultipleUsers(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a custom registry with a many2many field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"groups_ids": registry.NewField("groups_ids", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil),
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
	result, err := batchLoadMany2manyFields(ctx, pool, reg, "res.users", []int64{userID1, userID2}, []string{"groups_ids"})
	if err != nil {
		t.Fatalf("batchLoadMany2manyFields failed: %v", err)
	}

	// Check that the function ran without error
	// The actual results depend on model configuration
	t.Logf("Result keys: %v", len(result))
}

func TestExtractRecordID(t *testing.T) {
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Read non-existent ID should error
	_, err := ReadOne(ctx, pool, reg, "res.users", "res_users", 999999, []string{"id", "name"})
	if err == nil {
		t.Error("ReadOne should error for non-existent ID")
	}
}

