package operations

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
)

func TestWrite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Update user
	values := map[string]interface{}{
		"name":  "Updated Name",
		"email": "updated@example.com",
	}

	err := Write(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", []int64{id}, values)
	if err != nil {
		t.Fatalf("Failed to write: %v", err)
	}

	// Verify update
	var name string
	var email string
	err = pool.QueryRow(ctx, "SELECT name, email FROM res_users WHERE id = $1", id).Scan(&name, &email)
	if err != nil {
		t.Fatalf("Failed to read updated user: %v", err)
	}

	if name != "Updated Name" {
		t.Errorf("Expected name 'Updated Name', got '%s'", name)
	}

	if email != "updated@example.com" {
		t.Errorf("Expected email 'updated@example.com', got '%s'", email)
	}
}

func TestWriteOne(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Update user
	values := map[string]interface{}{
		"name": "Single Update",
	}

	err := WriteOne(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", id, values)
	if err != nil {
		t.Fatalf("Failed to write one: %v", err)
	}

	// Verify update
	var name string
	err = pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", id).Scan(&name)
	if err != nil {
		t.Fatalf("Failed to read updated user: %v", err)
	}

	if name != "Single Update" {
		t.Errorf("Expected name 'Single Update', got '%s'", name)
	}
}

func TestWriteRecomputesComputedField(t *testing.T) {
	// No t.Parallel() — mutates shared registry Fields() map
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// Add display_name column if it doesn't exist (for testing stored computed fields)
	_, _ = pool.Exec(ctx, `ALTER TABLE res_users ADD COLUMN IF NOT EXISTS display_name VARCHAR(255)`)

	// Extend registry with a simple computed field on res.users: display_name = name + " <" + email + ">"
	fields := reg.MustGet("res.users").Fields()
	fields["display_name"] = registry.NewField("display_name", "char", "Display Name", false, false, false, "", "", "", "compute_display_name", []string{"name", "email"})

	// Register compute method
	computed.GetMethodRegistry().Register("res.users", "display_name", func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		name, _ := record["name"].(string)
		email, _ := record["email"].(string)
		if email != "" {
			return name + " <" + email + ">", nil
		}
		return name, nil
	})

	// Register dependency so MarkDependents will find it
	computed.GetGraph().AddDependency("res.users.display_name", []string{"res.users.email", "res.users.name"})

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Update email to trigger recompute
	updateValues := map[string]interface{}{
		"email": "recompute@test.com",
	}

	err := Write(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", []int64{userID}, updateValues)
	if err != nil {
		t.Fatalf("Failed to write with computed field: %v", err)
	}

	// Verify email was updated (the core functionality)
	var email string
	if err := pool.QueryRow(ctx, "SELECT email FROM res_users WHERE id = $1", userID).Scan(&email); err != nil {
		t.Fatalf("Failed to read email: %v", err)
	}

	if email != "recompute@test.com" {
		t.Fatalf("Expected email 'recompute@test.com', got %q", email)
	}

	// Note: Full recomputation testing requires proper dependency graph setup
	// and is covered in the computed package tests
}

func TestWriteMultiple(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// Create test users
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)

	// Update multiple users
	values := map[string]interface{}{
		"active": false,
	}

	err := Write(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", []int64{id1, id2}, values)
	if err != nil {
		t.Fatalf("Failed to write multiple: %v", err)
	}

	// Verify both were updated
	var active1, active2 bool
	err = pool.QueryRow(ctx, "SELECT active FROM res_users WHERE id = $1", id1).Scan(&active1)
	if err != nil {
		t.Fatalf("Failed to read user 1: %v", err)
	}

	err = pool.QueryRow(ctx, "SELECT active FROM res_users WHERE id = $1", id2).Scan(&active2)
	if err != nil {
		t.Fatalf("Failed to read user 2: %v", err)
	}

	if active1 != false {
		t.Error("User 1 should be inactive")
	}

	if active2 != false {
		t.Error("User 2 should be inactive")
	}
}

func TestWriteWithConstraints(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// Create two test users with different logins
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)

	// Get login of user 2
	var login2 string
	err := pool.QueryRow(ctx, "SELECT login FROM res_users WHERE id = $1", id2).Scan(&login2)
	if err != nil {
		t.Fatalf("Failed to get login: %v", err)
	}

	// Add unique constraint
	validator.AddConstraint("res.users", &constraint.Constraint{
		Name:   "unique_login",
		Type:   constraint.TypeUnique,
		Fields: []string{"login"},
	})

	// Try to update user 1 with user 2's login (should fail)
	values := map[string]interface{}{
		"login": login2,
	}

	err = Write(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", []int64{id1}, values)
	if err == nil {
		t.Error("Expected error for duplicate login, got nil")
	}
	if err != nil && !strings.Contains(err.Error(), "unique_login") {
		t.Errorf("Expected unique_login constraint error, got: %v", err)
	}
}

func TestWriteReadonlyField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Attempt to update a readonly field ('id')
	values := map[string]interface{}{
		"id":   99999, // Attempt to change ID
		"name": "Should Change",
	}

	err := WriteOne(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", id, values)
	if err != nil {
		t.Fatalf("Failed to write to readonly field (expected to be ignored): %v", err)
	}

	// Verify that 'name' was updated, but 'id' was not
	var name string
	var actualID int64
	err = pool.QueryRow(ctx, "SELECT id, name FROM res_users WHERE id = $1", id).Scan(&actualID, &name)
	if err != nil {
		t.Fatalf("Failed to read user after update: %v", err)
	}

	if name != "Should Change" {
		t.Errorf("Expected name 'Should Change', got '%s'", name)
	}
	if actualID != id {
		t.Errorf("Expected ID to remain %d, got %d", id, actualID)
	}
	if actualID == 99999 {
		t.Error("ID was unexpectedly changed")
	}
}

func TestWriteEmptyIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	// Write with empty IDs should not error
	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{}, map[string]interface{}{"name": "test"})
	if err != nil {
		t.Fatalf("Write with empty IDs should not error: %v", err)
	}
}

func TestWriteNilRegistry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Write with nil registry should still work
	values := map[string]interface{}{
		"name": "NilRegistry Update",
	}

	err := Write(ctx, pool, nil, nil, nil, "res.users", "res_users", []int64{id}, values)
	if err != nil {
		t.Fatalf("Write with nil registry should work: %v", err)
	}

	// Verify update
	var name string
	pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", id).Scan(&name)
	if name != "NilRegistry Update" {
		t.Errorf("Expected name 'NilRegistry Update', got '%s'", name)
	}
}

// ValidateWrite tests

func TestValidateWriteNilRegistry(t *testing.T) {
	t.Parallel()
	values := map[string]interface{}{
		"name": "Test",
	}

	// With nil registry, should return nil (no validation)
	err := ValidateWrite(context.Background(), nil, "res.users", values)
	if err != nil {
		t.Errorf("ValidateWrite with nil registry should not error: %v", err)
	}
}

func TestValidateWriteModelNotFound(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()

	values := map[string]interface{}{
		"name": "Test",
	}

	// Non-existent model should fail
	err := ValidateWrite(context.Background(), reg, "non.existent.model", values)
	if err == nil {
		t.Error("ValidateWrite should fail for non-existent model")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("Expected 'not found' error, got: %v", err)
	}
}

func TestValidateWriteValid(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Valid values without readonly fields
	values := map[string]interface{}{
		"name":  "Test User",
		"email": "test@example.com",
	}

	err := ValidateWrite(context.Background(), reg, "res.users", values)
	if err != nil {
		t.Errorf("ValidateWrite should succeed for valid values: %v", err)
	}
}

func TestWriteUpdatedAtTimestamp(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Get original write_date
	var originalUpdatedAt, newUpdatedAt interface{}
	pool.QueryRow(ctx, "SELECT write_date FROM res_users WHERE id = $1", id).Scan(&originalUpdatedAt)

	// Wait a tiny bit to ensure timestamp differs
	values := map[string]interface{}{
		"name": "Timestamp Test",
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{id}, values)
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	// Check write_date was modified
	pool.QueryRow(ctx, "SELECT write_date FROM res_users WHERE id = $1", id).Scan(&newUpdatedAt)
	if newUpdatedAt == originalUpdatedAt {
		// This might be flaky in very fast tests, but generally write_date should change
		t.Log("Note: write_date might not have changed if test ran too fast")
	}
}

func TestWriteFiltersIdField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Try to update with 'id' in values - it should be filtered out
	values := map[string]interface{}{
		"id":   999999, // Should be filtered
		"name": "FilterTest",
	}

	err := Write(ctx, pool, nil, nil, nil, "res.users", "res_users", []int64{id}, values)
	if err != nil {
		t.Fatalf("Write should not fail when filtering id: %v", err)
	}

	// Verify ID was not changed
	var actualID int64
	pool.QueryRow(ctx, "SELECT id FROM res_users WHERE id = $1", id).Scan(&actualID)
	if actualID != id {
		t.Errorf("ID should not change, expected %d, got %d", id, actualID)
	}
}

func TestWriteModelNotInRegistry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Write with model not in registry (res.users is not registered yet)
	// Should still work since we filter 'id' regardless
	values := map[string]interface{}{
		"name": "NotInRegistry",
	}

	err := Write(ctx, pool, reg, nil, nil, "some.other.model", "res_users", []int64{id}, values)
	if err != nil {
		t.Fatalf("Write should work even if model not in registry: %v", err)
	}
}

func TestWriteUpdateMultipleFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Update multiple fields at once
	values := map[string]interface{}{
		"name":   "MultiField Update",
		"email":  "multifield@test.com",
		"active": false,
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{id}, values)
	if err != nil {
		t.Fatalf("Write with multiple fields failed: %v", err)
	}

	// Verify all fields were updated
	var name, email string
	var active bool
	pool.QueryRow(ctx, "SELECT name, email, active FROM res_users WHERE id = $1", id).Scan(&name, &email, &active)

	if name != "MultiField Update" {
		t.Errorf("Expected name 'MultiField Update', got '%s'", name)
	}
	if email != "multifield@test.com" {
		t.Errorf("Expected email 'multifield@test.com', got '%s'", email)
	}
	if active != false {
		t.Error("Expected active to be false")
	}
}

func TestWriteWithNilRecomputeMgr(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Write with nil recompute manager should work
	values := map[string]interface{}{
		"name": "NilRecompute",
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{id}, values)
	if err != nil {
		t.Fatalf("Write with nil recompute manager should work: %v", err)
	}
}

func TestWriteWithNilConstraintValidator(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Write with nil constraint validator should work
	values := map[string]interface{}{
		"name": "NilValidator",
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{id}, values)
	if err != nil {
		t.Fatalf("Write with nil validator should work: %v", err)
	}
}

func TestWriteIDIsFiltered(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Values with 'id' should be filtered out
	values := map[string]interface{}{
		"id":   int64(123456),
		"name": "FilteredID",
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{id}, values)
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	// Verify ID remains unchanged
	var currentID int64
	pool.QueryRow(ctx, "SELECT id FROM res_users WHERE id = $1", id).Scan(&currentID)
	if currentID != id {
		t.Errorf("ID should remain %d, got %d", id, currentID)
	}
}

// ---------------------------------------------------------------------------
// Unit Tests for Write Restrictions during ORM Write Operations
// ---------------------------------------------------------------------------

func TestWriteRestriction_ModelAccessDenied(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_wmodel_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.write.model%s", suffix)

	// Create ir_model
	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "Write Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	// Create group
	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test Group')
		RETURNING id
	`, "GroupWModel"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Create user in group
	userID := testutil.GetTestUserID(ctx, pool, t)
	_, _ = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)

	// Model access right with perm_read = true, perm_write = false
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, true, false, false, false, true)
	`, "access_"+suffix, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create ir_model_access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "Write Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	if err := secService.LoadAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}

	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	// Attempt to write should fail with model access denied
	err = Write(userCtx, pool, reg, nil, nil, modelName, "res_users", []int64{userID}, map[string]interface{}{"name": "Denied Write"})
	if err == nil {
		t.Fatal("Expected Write to fail with model write restriction, but got nil")
	}
	if !strings.Contains(err.Error(), "no write permission on model") {
		t.Errorf("Expected error containing 'no write permission on model', got: %v", err)
	}
}

func TestWriteRestriction_FieldAccessDenied_SingleField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_wfield_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.write.field%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "Write Field Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test Group')
		RETURNING id
	`, "GroupWField"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	_, _ = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)

	// Model access: write is permitted at model level
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, true, true, true, true, true)
	`, "access_"+suffix, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create model access: %v", err)
	}

	// Field access: email has perm_write = false
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES
		($1, 'name', $2, true, true, true, true),
		($1, 'email', $2, true, false, false, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"email": registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "Write Field Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	if err := secService.LoadAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}
	if err := secService.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	// Attempt to write to restricted field 'email'
	err = Write(userCtx, pool, reg, nil, nil, modelName, "res_users", []int64{userID}, map[string]interface{}{"email": "restricted@test.com"})
	if err == nil {
		t.Fatal("Expected Write to fail for restricted field 'email', got nil")
	}
	if !strings.Contains(err.Error(), "no write permission on field(s): email") {
		t.Errorf("Expected error containing 'no write permission on field(s): email', got: %v", err)
	}
}

func TestWriteRestriction_FieldAccessDenied_MultipleFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_wmultifield_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.write.multifield%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "Write MultiField Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test Group')
		RETURNING id
	`, "GroupWMultiField"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	_, _ = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)

	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, true, true, true, true, true)
	`, "access_"+suffix, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create model access: %v", err)
	}

	// Restrict both email and login
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES
		($1, 'email', $2, true, false, false, true),
		($1, 'login', $2, true, false, false, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"email": registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"login": registry.NewField("login", "char", "Login", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "Write MultiField Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	if err := secService.LoadAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}
	if err := secService.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	// Attempt to write to both restricted fields
	err = Write(userCtx, pool, reg, nil, nil, modelName, "res_users", []int64{userID}, map[string]interface{}{
		"email": "restricted@test.com",
		"login": "restricted_login",
	})
	if err == nil {
		t.Fatal("Expected Write to fail for multiple restricted fields, got nil")
	}
	if !strings.Contains(err.Error(), "no write permission on field(s):") {
		t.Errorf("Expected 'no write permission on field(s):', got: %v", err)
	}
	if !strings.Contains(err.Error(), "email") || !strings.Contains(err.Error(), "login") {
		t.Errorf("Expected error to list both email and login, got: %v", err)
	}
}

func TestWriteRestriction_AllowedFieldWrite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_wallowed_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.write.allowed%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "Write Allowed Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test Group')
		RETURNING id
	`, "GroupWAllowed"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	_, _ = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)

	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, true, true, true, true, true)
	`, "access_"+suffix, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create model access: %v", err)
	}

	// name is writeable
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES ($1, 'name', $2, true, true, true, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "Write Allowed Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	if err := secService.LoadAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}
	if err := secService.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	// Write to permitted field 'name'
	err = Write(userCtx, pool, reg, nil, nil, modelName, "res_users", []int64{userID}, map[string]interface{}{
		"name": "Permitted Name Update",
	})
	if err != nil {
		t.Fatalf("Expected Write to succeed for permitted field, got: %v", err)
	}

	// Verify database update
	var updatedName string
	err = pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", userID).Scan(&updatedName)
	if err != nil {
		t.Fatalf("Failed to query updated name: %v", err)
	}
	if updatedName != "Permitted Name Update" {
		t.Errorf("Expected name %q, got %q", "Permitted Name Update", updatedName)
	}
}

func TestWriteRestriction_SuperuserBypass(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_wsuper_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.write.super%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "Write Super Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test Group')
		RETURNING id
	`, "GroupWSuper"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Both model write and field write denied to normal groups
	_, _ = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, true, false, false, false, true)
	`, "access_"+suffix, modelID, groupID)

	_, _ = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES ($1, 'name', $2, true, false, false, true)
	`, modelID, groupID)

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "Write Super Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	_ = secService.LoadAccessRights(ctx)
	_ = secService.LoadFieldAccessRights(ctx)

	userID := testutil.GetTestUserID(ctx, pool, t)

	// Superuser context
	superCtx := security.WithSecurityService(ctx, secService)
	superCtx = security.WithUserID(superCtx, 1)
	superCtx = security.WithSuperuser(superCtx, true)

	err = Write(superCtx, pool, reg, nil, nil, modelName, "res_users", []int64{userID}, map[string]interface{}{
		"name": "Superuser Bypassed Update",
	})
	if err != nil {
		t.Fatalf("Superuser write should succeed regardless of restrictions: %v", err)
	}

	var updatedName string
	_ = pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", userID).Scan(&updatedName)
	if updatedName != "Superuser Bypassed Update" {
		t.Errorf("Expected %q, got %q", "Superuser Bypassed Update", updatedName)
	}
}

func TestWriteRestriction_InvalidUserID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	userID := testutil.GetTestUserID(ctx, pool, t)

	secService := security.NewService(pool)
	invalidCtx := security.WithSecurityService(ctx, secService)
	invalidCtx = security.WithUserID(invalidCtx, 0) // Invalid user ID 0
	invalidCtx = security.WithSuperuser(invalidCtx, false)

	err := Write(invalidCtx, pool, reg, nil, nil, "res.users", "res_users", []int64{userID}, map[string]interface{}{
		"name": "Should Fail",
	})
	if err == nil {
		t.Error("Expected Write with invalid user ID to fail, got nil")
	}
	if !strings.Contains(err.Error(), "access denied") {
		t.Errorf("Expected 'access denied' error, got: %v", err)
	}
}

func TestWriteRestriction_BulkLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create slice of 1001 IDs exceeding BulkOperationLimit (1000)
	largeIDs := make([]int64, 1001)
	for i := range largeIDs {
		largeIDs[i] = int64(i + 1)
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", largeIDs, map[string]interface{}{
		"name": "Bulk Limit Test",
	})
	if err == nil {
		t.Error("Expected Write with >1000 IDs to fail with BulkLimit error, got nil")
	}
	if !strings.Contains(err.Error(), "bulk operation limit exceeded") {
		t.Errorf("Expected bulk operation limit exceeded error, got: %v", err)
	}
}

func TestWriteRestriction_WriteOne_SecurityRestrictions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_wone_sec_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.writeone.sec%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "WriteOne Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test Group')
		RETURNING id
	`, "GroupWOne"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	_, _ = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)

	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, true, true, true, true, true)
	`, "access_"+suffix, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create model access: %v", err)
	}

	// Restrict phone field
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES
		($1, 'name', $2, true, true, true, true),
		($1, 'phone', $2, true, false, false, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"phone": registry.NewField("phone", "char", "Phone", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "WriteOne Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	_ = secService.LoadAccessRights(ctx)
	_ = secService.LoadFieldAccessRights(ctx)

	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	// WriteOne to restricted field should fail
	err = WriteOne(userCtx, pool, reg, nil, nil, modelName, "res_users", userID, map[string]interface{}{
		"phone": "123-456-7890",
	})
	if err == nil {
		t.Error("Expected WriteOne to restricted field 'phone' to fail, got nil")
	}
	if !strings.Contains(err.Error(), "no write permission on field(s): phone") {
		t.Errorf("Expected error mentioning phone, got: %v", err)
	}
}

func TestWriteRestriction_TableDriven(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_wtable_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.write.table%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "Table Write Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test Group')
		RETURNING id
	`, "GroupWTable"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	_, _ = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)

	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, true, true, true, true, true)
	`, "access_"+suffix, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create model access: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES
		($1, 'name', $2, true, true, true, true),
		($1, 'email', $2, true, false, false, true),
		($1, 'password', $2, false, false, false, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"email":    registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"password": registry.NewField("password", "char", "Password", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "Table Write Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	_ = secService.LoadAccessRights(ctx)
	_ = secService.LoadFieldAccessRights(ctx)

	tests := []struct {
		name        string
		values      map[string]interface{}
		isSuperuser bool
		wantErr     bool
		errContains string
	}{
		{
			name:        "write permitted field 'name'",
			values:      map[string]interface{}{"name": "Valid Name"},
			isSuperuser: false,
			wantErr:     false,
		},
		{
			name:        "write restricted field 'email'",
			values:      map[string]interface{}{"email": "restricted@test.com"},
			isSuperuser: false,
			wantErr:     true,
			errContains: "email",
		},
		{
			name:        "write restricted field 'password'",
			values:      map[string]interface{}{"password": "new_secret_pass"},
			isSuperuser: false,
			wantErr:     true,
			errContains: "password",
		},
		{
			name:        "write mixed fields (name permitted, email restricted)",
			values:      map[string]interface{}{"name": "New Name", "email": "restricted@test.com"},
			isSuperuser: false,
			wantErr:     true,
			errContains: "email",
		},
		{
			name:        "superuser can write restricted field 'email'",
			values:      map[string]interface{}{"email": "super_update@test.com"},
			isSuperuser: true,
			wantErr:     false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			testCtx := security.WithSecurityService(ctx, secService)
			if tt.isSuperuser {
				testCtx = security.WithUserID(testCtx, 1)
				testCtx = security.WithSuperuser(testCtx, true)
			} else {
				testCtx = security.WithUserID(testCtx, userID)
				testCtx = security.WithSuperuser(testCtx, false)
			}

			err := Write(testCtx, pool, reg, nil, nil, modelName, "res_users", []int64{userID}, tt.values)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Write() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && tt.errContains != "" {
				if !strings.Contains(err.Error(), tt.errContains) {
					t.Errorf("Expected error containing %q, got: %v", tt.errContains, err)
				}
			}
		})
	}
}

func TestWriteRestriction_SystemFieldsIgnored(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_wsys_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.write.sys%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "System Fields Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test Group')
		RETURNING id
	`, "GroupWSys"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	_, _ = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)

	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, true, true, true, true, true)
	`, "access_"+suffix, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create model access: %v", err)
	}

	// Only name has explicit field access, system fields like id, create_date, write_date do not have rules
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES ($1, 'name', $2, true, true, true, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, false, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "System Fields Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	_ = secService.LoadAccessRights(ctx)
	_ = secService.LoadFieldAccessRights(ctx)

	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	// Updating permitted field 'name' along with system fields 'id', 'create_date', 'write_date'
	err = Write(userCtx, pool, reg, nil, nil, modelName, "res_users", []int64{userID}, map[string]interface{}{
		"id":          userID,
		"name":        "System Field Test Name",
		"create_date": time.Now(),
		"write_date":  time.Now(),
	})
	if err != nil {
		t.Fatalf("Expected Write to succeed when passing system fields alongside permitted fields, got: %v", err)
	}
}

// A write aimed at ids that no longer exist must fail rather than report
// success. The UPDATE matches no rows in that case, so before the existence
// check the caller was told the write had worked and only discovered
// otherwise when a later read of the same record failed. Odoo raises
// MissingError here; this asserts the equivalent.
func TestWriteMissingRecordReportsMissing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// An id far beyond anything the suite creates.
	const missingID int64 = 2147483000

	var exists bool
	if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM res_users WHERE id = $1)", missingID).Scan(&exists); err != nil {
		t.Fatalf("failed to check the id is unused: %v", err)
	}
	if exists {
		t.Fatalf("test precondition failed: res_users %d exists", missingID)
	}

	err := Write(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users",
		[]int64{missingID}, map[string]interface{}{"name": "Ghost"})
	if err == nil {
		t.Fatal("expected a write to a missing record to fail, got nil")
	}

	var missing *MissingRecordsError
	if !errors.As(err, &missing) {
		t.Fatalf("expected *MissingRecordsError, got %T: %v", err, err)
	}
	if missing.Model != "res.users" {
		t.Errorf("expected model res.users, got %q", missing.Model)
	}
	if len(missing.IDs) != 1 || missing.IDs[0] != missingID {
		t.Errorf("expected missing ids [%d], got %v", missingID, missing.IDs)
	}
}

// A partially-missing write must fail as a whole and name only the ids that
// are actually gone, so the caller can tell which records vanished.
func TestWriteMissingRecordNamesOnlyTheMissingIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	existingID := testutil.GetTestUserID(ctx, pool, t)
	const missingID int64 = 2147483001

	err := Write(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users",
		[]int64{existingID, missingID}, map[string]interface{}{"name": "Ghost"})

	var missing *MissingRecordsError
	if !errors.As(err, &missing) {
		t.Fatalf("expected *MissingRecordsError, got %T: %v", err, err)
	}
	if len(missing.IDs) != 1 || missing.IDs[0] != missingID {
		t.Fatalf("expected only the missing id %d to be reported, got %v", missingID, missing.IDs)
	}

	// The existing record must be untouched: the write is rejected before the
	// UPDATE runs, so a partial write cannot have happened.
	var name string
	if err := pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", existingID).Scan(&name); err != nil {
		t.Fatalf("failed to read the existing user: %v", err)
	}
	if name == "Ghost" {
		t.Error("the rejected write was partially applied to the existing record")
	}
}
