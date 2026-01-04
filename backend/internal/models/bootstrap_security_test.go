package models

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

// bootstrapTestCounter provides unique identifiers for test isolation
var bootstrapTestCounter int64

// uniqueModelName generates a unique model name for test isolation
func uniqueModelName(prefix string) string {
	return fmt.Sprintf("%s.%d.%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&bootstrapTestCounter, 1))
}

func TestBootstrapDefaultAccessRights(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	// Create registry and register test models
	reg := registry.GetRegistry()
	
	// Register test models
	testModel1 := registry.NewModel(
		"test.model1",
		"test_model1",
		"Test Model 1",
		"manual",
		map[string]*registry.Field{
			"id": registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		},
	)
	testModel2 := registry.NewModel(
		"test.model2",
		"test_model2",
		"Test Model 2",
		"manual",
		map[string]*registry.Field{
			"id": registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		},
	)
	
	if err := reg.Register(testModel1); err != nil {
		t.Fatalf("Failed to register test model 1: %v", err)
	}
	if err := reg.Register(testModel2); err != nil {
		t.Fatalf("Failed to register test model 2: %v", err)
	}

	// Bootstrap models first (required for access rights)
	if err := BootstrapModels(ctx, dbPool, reg); err != nil {
		t.Fatalf("Failed to bootstrap models: %v", err)
	}

	// Test BootstrapDefaultAccessRights
	err := BootstrapDefaultAccessRights(ctx, dbPool, reg)
	if err != nil {
		t.Fatalf("BootstrapDefaultAccessRights failed: %v", err)
	}

	// Verify admin group was created
	var adminGroupID int64
	err = dbPool.QueryRow(ctx, `
		SELECT id FROM res_groups WHERE name = 'Administration / Access Rights'
	`).Scan(&adminGroupID)
	if err != nil {
		t.Fatalf("Admin group was not created: %v", err)
	}

	// Verify access rights were created for both models
	var count int
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_model_access ima
		JOIN ir_model im ON ima.model_id = im.id
		WHERE im.model IN ('test.model1', 'test.model2')
		AND ima.group_id = $1
		AND ima.perm_read = true
		AND ima.perm_write = true
		AND ima.perm_create = true
		AND ima.perm_unlink = true
		AND ima.active = true
	`, adminGroupID).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query access rights: %v", err)
	}
	if count != 2 {
		t.Errorf("Expected 2 access rights, got %d", count)
	}

	// Test idempotency - should not create duplicates
	err = BootstrapDefaultAccessRights(ctx, dbPool, reg)
	if err != nil {
		t.Fatalf("BootstrapDefaultAccessRights failed on second call: %v", err)
	}

	// Verify still only 2 access rights
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_model_access ima
		JOIN ir_model im ON ima.model_id = im.id
		WHERE im.model IN ('test.model1', 'test.model2')
		AND ima.group_id = $1
	`, adminGroupID).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query access rights: %v", err)
	}
	if count != 2 {
		t.Errorf("Expected 2 access rights after second call, got %d", count)
	}
}

func TestBootstrapDefaultAccessRightsWithExistingGroup(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	// Create or get admin group
	var adminGroupID int64
	// First try to get existing group
	err := dbPool.QueryRow(ctx, `
		SELECT id FROM res_groups WHERE name = 'Administration / Access Rights'
	`).Scan(&adminGroupID)
	if err != nil {
		// Group doesn't exist, create it
		err = dbPool.QueryRow(ctx, `
			INSERT INTO res_groups (name, created_at, updated_at)
			VALUES ('Administration / Access Rights', NOW(), NOW())
			RETURNING id
		`).Scan(&adminGroupID)
		if err != nil {
			t.Fatalf("Failed to create admin group: %v", err)
		}
	}

	// Use unique model name to avoid conflicts
	modelName := uniqueModelName("test.existing")

	// Register and bootstrap model with unique name
	reg := registry.GetRegistry()
	testModel := registry.NewModel(
		modelName,
		"test_existing_"+fmt.Sprintf("%d", time.Now().UnixNano()),
		"Test Existing",
		"manual",
		map[string]*registry.Field{
			"id": registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		},
	)
	if err := reg.Register(testModel); err != nil {
		t.Logf("Model already registered (expected in shared registry): %v", err)
	}
	BootstrapModels(ctx, dbPool, reg)

	// Should work with existing group
	err = BootstrapDefaultAccessRights(ctx, dbPool, reg)
	if err != nil {
		t.Fatalf("BootstrapDefaultAccessRights failed with existing group: %v", err)
	}

	// Verify access right was created for our specific model
	var count int
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_model_access ima
		JOIN ir_model im ON ima.model_id = im.id
		WHERE im.model = $1 AND ima.group_id = $2
	`, modelName, adminGroupID).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query access rights: %v", err)
	}
	if count < 1 {
		t.Errorf("Expected at least 1 access right for model %s, got 0", modelName)
	}
}

func TestBootstrapDefaultAccessRightsSkipsMissingModels(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	// Use unique model name
	modelName := uniqueModelName("test.notbootstrapped")

	// Register model but don't bootstrap it (so it's not in ir_model table)
	reg := registry.GetRegistry()
	testModel := registry.NewModel(
		modelName,
		"test_notbootstrapped_"+fmt.Sprintf("%d", time.Now().UnixNano()),
		"Test Not Bootstrapped",
		"manual",
		map[string]*registry.Field{},
	)
	if err := reg.Register(testModel); err != nil {
		t.Logf("Model already registered: %v", err)
	}

	// NOTE: We intentionally skip calling BootstrapModels for this model
	// to test that BootstrapDefaultAccessRights handles missing models gracefully

	// Should not error even though model is not in database
	err := BootstrapDefaultAccessRights(ctx, dbPool, reg)
	if err != nil {
		t.Fatalf("BootstrapDefaultAccessRights should skip missing models: %v", err)
	}

	// Verify no access rights were created for non-existent model
	// Since the model is not in ir_model, this query should return 0
	var count int
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_model_access ima
		JOIN ir_model im ON ima.model_id = im.id
		WHERE im.model = $1
	`, modelName).Scan(&count)
	if err != nil {
		// No error expected, just 0 count
		t.Logf("Query error (acceptable): %v", err)
	}
	if count > 0 {
		t.Errorf("Expected no access rights for non-bootstrapped model %s, got %d", modelName, count)
	}
}

func TestBootstrapDefaultAccessRightsWithEmptyRegistry(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	reg := registry.GetRegistry()

	// Should not error with empty registry
	err := BootstrapDefaultAccessRights(ctx, dbPool, reg)
	if err != nil {
		t.Fatalf("BootstrapDefaultAccessRights should handle empty registry: %v", err)
	}

	// Admin group should still be created
	var adminGroupID int64
	err = dbPool.QueryRow(ctx, `
		SELECT id FROM res_groups WHERE name = 'Administration / Access Rights'
	`).Scan(&adminGroupID)
	if err != nil {
		t.Fatalf("Admin group should be created even with empty registry: %v", err)
	}
}

func TestBootstrapDefaultAccessRightsFullPermissions(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	reg := registry.GetRegistry()
	testModel := registry.NewModel(
		"test.permissions",
		"test_permissions",
		"Test Permissions",
		"manual",
		map[string]*registry.Field{},
	)
	reg.Register(testModel)
	BootstrapModels(ctx, dbPool, reg)
	BootstrapDefaultAccessRights(ctx, dbPool, reg)

	// Verify all permissions are set to true
	var read, write, create, unlink, active bool
	var adminGroupID int64
	err := dbPool.QueryRow(ctx, `
		SELECT id FROM res_groups WHERE name = 'Administration / Access Rights'
	`).Scan(&adminGroupID)
	if err != nil {
		t.Fatalf("Failed to get admin group: %v", err)
	}

	err = dbPool.QueryRow(ctx, `
		SELECT perm_read, perm_write, perm_create, perm_unlink, active
		FROM ir_model_access ima
		JOIN ir_model im ON ima.model_id = im.id
		WHERE im.model = 'test.permissions' AND ima.group_id = $1
	`, adminGroupID).Scan(&read, &write, &create, &unlink, &active)
	if err != nil {
		t.Fatalf("Failed to query permissions: %v", err)
	}

	if !read {
		t.Error("Expected perm_read to be true")
	}
	if !write {
		t.Error("Expected perm_write to be true")
	}
	if !create {
		t.Error("Expected perm_create to be true")
	}
	if !unlink {
		t.Error("Expected perm_unlink to be true")
	}
	if !active {
		t.Error("Expected active to be true")
	}
}

// Test that models are properly set up for field access rights
// Note: Field access rights are loaded from ir_model_fields_access table
// but there's no bootstrap function for them - they must be created manually
func TestModelsReadyForFieldAccessRights(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	reg := registry.GetRegistry()
	testModel := registry.NewModel(
		"test.fieldaccess",
		"test_fieldaccess",
		"Test Field Access",
		"manual",
		map[string]*registry.Field{
			"id":    registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name":  registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
			"email": registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		},
	)
	reg.Register(testModel)
	BootstrapModels(ctx, dbPool, reg)

	// Verify model is in database (required for field access rights)
	var modelID int64
	err := dbPool.QueryRow(ctx, `
		SELECT id FROM ir_model WHERE model = 'test.fieldaccess'
	`).Scan(&modelID)
	if err != nil {
		t.Fatalf("Model should be in database for field access rights: %v", err)
	}

	// Verify we can create field access rights for this model
	// (This tests that the model is properly set up)
	var adminGroupID int64
	err = dbPool.QueryRow(ctx, `
		SELECT id FROM res_groups WHERE name = 'Administration / Access Rights'
	`).Scan(&adminGroupID)
	if err != nil {
		// Create group if it doesn't exist
		err = dbPool.QueryRow(ctx, `
			INSERT INTO res_groups (name, created_at, updated_at)
			VALUES ('Administration / Access Rights', NOW(), NOW())
			RETURNING id
		`).Scan(&adminGroupID)
		if err != nil {
			t.Fatalf("Failed to create admin group: %v", err)
		}
	}

	// Test creating field access right (this verifies model is ready)
	_, err = dbPool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (
			model_id, field_name, group_id, perm_read, perm_write, perm_create, active
		) VALUES ($1, $2, $3, true, true, true, true)
		ON CONFLICT DO NOTHING
	`, modelID, "email", adminGroupID)
	if err != nil {
		t.Fatalf("Failed to create field access right (model not ready): %v", err)
	}

	// Verify field access right was created
	var count int
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_model_fields_access
		WHERE model_id = $1 AND field_name = 'email'
	`, modelID).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query field access rights: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 field access right, got %d", count)
	}
}

// Test that models are properly set up for record rules
func TestModelsReadyForRecordRules(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	reg := registry.GetRegistry()
	testModel := registry.NewModel(
		"test.recordrules",
		"test_recordrules",
		"Test Record Rules",
		"manual",
		map[string]*registry.Field{},
	)
	reg.Register(testModel)
	BootstrapModels(ctx, dbPool, reg)

	// Verify model is in database (required for record rules)
	var modelID int64
	err := dbPool.QueryRow(ctx, `
		SELECT id FROM ir_model WHERE model = 'test.recordrules'
	`).Scan(&modelID)
	if err != nil {
		t.Fatalf("Model should be in database for record rules: %v", err)
	}

	// Test creating record rule (this verifies model is ready)
	_, err = dbPool.Exec(ctx, `
		INSERT INTO ir_rule (
			name, model_id, domain, groups_ids, active, global
		) VALUES ($1, $2, $3, $4, true, false)
	`, "Test Rule", modelID, "[('active', '=', True)]", []int64{})
	if err != nil {
		t.Fatalf("Failed to create record rule (model not ready): %v", err)
	}

	// Verify record rule was created
	var count int
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_rule
		WHERE model_id = $1 AND name = 'Test Rule'
	`, modelID).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query record rules: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 record rule, got %d", count)
	}
}

// Integration test: Test complete bootstrap flow
func TestCompleteBootstrapFlow(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	reg := registry.GetRegistry()
	
	// Register multiple models
	models := []struct {
		name        string
		table       string
		description string
	}{
		{"test.complete1", "test_complete1", "Complete Test 1"},
		{"test.complete2", "test_complete2", "Complete Test 2"},
		{"test.complete3", "test_complete3", "Complete Test 3"},
	}

	for _, m := range models {
		model := registry.NewModel(
			m.name,
			m.table,
			m.description,
			"manual",
			map[string]*registry.Field{
				"id": registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			},
		)
		reg.Register(model)
	}

	// Step 1: Bootstrap models
	err := BootstrapModels(ctx, dbPool, reg)
	if err != nil {
		t.Fatalf("BootstrapModels failed: %v", err)
	}

	// Step 2: Bootstrap access rights
	err = BootstrapDefaultAccessRights(ctx, dbPool, reg)
	if err != nil {
		t.Fatalf("BootstrapDefaultAccessRights failed: %v", err)
	}

	// Verify all models have access rights
	var count int
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_model_access ima
		JOIN ir_model im ON ima.model_id = im.id
		WHERE im.model LIKE 'test.complete%'
	`).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to query access rights: %v", err)
	}
	if count != 3 {
		t.Errorf("Expected 3 access rights, got %d", count)
	}

	// Verify models are ready for field access rights
	for _, m := range models {
		var modelID int64
		err = dbPool.QueryRow(ctx, `
			SELECT id FROM ir_model WHERE model = $1
		`, m.name).Scan(&modelID)
		if err != nil {
			t.Errorf("Model %s not found in database: %v", m.name, err)
			continue
		}

		// Verify we can create field access rights
		_, err = dbPool.Exec(ctx, `
			INSERT INTO ir_model_fields_access (
				model_id, field_name, group_id, perm_read, perm_write, perm_create, active
			) VALUES ($1, 'test_field', 1, true, true, true, true)
			ON CONFLICT DO NOTHING
		`, modelID)
		if err != nil {
			t.Errorf("Failed to create field access right for %s: %v", m.name, err)
		}
	}

	// Verify models are ready for record rules
	for _, m := range models {
		var modelID int64
		err = dbPool.QueryRow(ctx, `
			SELECT id FROM ir_model WHERE model = $1
		`, m.name).Scan(&modelID)
		if err != nil {
			t.Errorf("Model %s not found in database: %v", m.name, err)
			continue
		}

		// Verify we can create record rules
		_, err = dbPool.Exec(ctx, `
			INSERT INTO ir_rule (
				name, model_id, domain, groups_ids, active, global
			) VALUES ($1, $2, '[]', $3, true, false)
			ON CONFLICT DO NOTHING
		`, "Test Rule for "+m.name, modelID, []int64{})
		if err != nil {
			t.Errorf("Failed to create record rule for %s: %v", m.name, err)
		}
	}
}

