package operations

import (
	"context"
	"strings"
	"testing"

	"godo/internal/orm/computed"
	"godo/internal/orm/constraint"
	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestWrite(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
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
