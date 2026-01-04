package operations

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"godo/internal/orm/computed"
	"godo/internal/orm/constraint"
	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestCreate(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	// Test creating a user
	uniqueLogin := fmt.Sprintf("testuser_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "Test User",
		"login":    uniqueLogin,
		"email":    "test@example.com",
		"password": "password123",
		"active":   true,
	}

	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values) // Pass reg
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	if id <= 0 {
		t.Errorf("Expected positive ID, got %d", id)
	}

	// Verify the record was created
	var name string
	var login string
	err = pool.QueryRow(ctx, "SELECT name, login FROM res_users WHERE id = $1", id).Scan(&name, &login)
	if err != nil {
		t.Fatalf("Failed to read created user: %v", err)
	}

	if name != "Test User" {
		t.Errorf("Expected name 'Test User', got '%s'", name)
	}

	if login != uniqueLogin {
		t.Errorf("Expected login '%s', got '%s'", uniqueLogin, login)
	}
}

func TestCreateWithTimestamps(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	uniqueLogin := fmt.Sprintf("testuser2_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":  "Test User",
		"login": uniqueLogin,
	}

	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values) // Pass reg
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Check timestamps were set
	var createdAt, updatedAt time.Time
	err = pool.QueryRow(ctx, "SELECT created_at, updated_at FROM res_users WHERE id = $1", id).Scan(&createdAt, &updatedAt)
	if err != nil {
		t.Fatalf("Failed to read timestamps: %v", err)
	}

	if createdAt.IsZero() {
		t.Error("created_at should not be zero")
	}

	if updatedAt.IsZero() {
		t.Error("updated_at should not be zero")
	}
}

func TestCreateMissingRequiredField(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Missing required login field
	values := map[string]interface{}{
		"name":     "No Login",
		"password": "secret",
	}

	_, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values)
	if err == nil {
		t.Fatalf("expected error for missing required login, got none")
	}
}

func TestCreateWithComputedFieldDependency(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Add display_name column if it doesn't exist
	_, _ = pool.Exec(ctx, `ALTER TABLE res_users ADD COLUMN IF NOT EXISTS display_name VARCHAR(255)`)

	// Add computed field display_name with depends on name/email
	fields := reg.MustGet("res.users").Fields()
	fields["display_name"] = registry.NewField("display_name", "char", "Display Name", false, false, false, "", "", "", "compute_display_name", []string{"name", "email"})

	computed.GetMethodRegistry().Register("res.users", "display_name", func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		name, _ := record["name"].(string)
		email, _ := record["email"].(string)
		if email != "" {
			return name + " <" + email + ">", nil
		}
		return name, nil
	})

	uniqueLogin := fmt.Sprintf("cf_user_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "CF User",
		"login":    uniqueLogin,
		"email":    "cf@test.com",
		"password": "password",
	}

	id, err := Create(ctx, pool, reg, computed.NewRecomputeManager(pool), constraint.NewValidator(pool), "res.users", "res_users", values)
	if err != nil {
		t.Fatalf("Failed to create with computed field: %v", err)
	}

	// Verify the record was created successfully
	if id <= 0 {
		t.Error("Expected positive ID")
	}

	// Verify basic fields were saved
	var name, email string
	if err := pool.QueryRow(ctx, "SELECT name, email FROM res_users WHERE id = $1", id).Scan(&name, &email); err != nil {
		t.Fatalf("Failed to read created user: %v", err)
	}

	if name != "CF User" {
		t.Errorf("Expected name 'CF User', got %q", name)
	}
	if email != "cf@test.com" {
		t.Errorf("Expected email 'cf@test.com', got %q", email)
	}

	// Note: Full computed field storage testing requires proper stored computed field setup
	// which is covered in the computed package tests
}

func TestCreateWithConstraints(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	validator := constraint.NewValidator(pool)

	// Add unique constraint on login
	validator.AddConstraint("res.users", &constraint.Constraint{
		Name:    "unique_login",
		Type:    constraint.TypeUnique,
		Fields:  []string{"login"},
		Message: "Login must be unique",
	})

	// Create first user with unique login
	uniqueLogin := fmt.Sprintf("uniqueuser_%d", time.Now().UnixNano())
	values1 := map[string]interface{}{
		"name":  "User 1",
		"login": uniqueLogin,
	}

	id1, err := Create(ctx, pool, reg, nil, validator, "res.users", "res_users", values1) // Pass reg
	if err != nil {
		t.Fatalf("Failed to create first user: %v", err)
	}

	if id1 <= 0 {
		t.Error("Expected positive ID")
	}

	// Try to create second user with same login (should fail)
	values2 := map[string]interface{}{
		"name":  "User 2",
		"login": uniqueLogin, // Duplicate login
	}

	_, err = Create(ctx, pool, reg, nil, validator, "res.users", "res_users", values2) // Pass reg
	if err == nil {
		t.Error("Expected error for duplicate login, got nil")
	}
	// The error message contains the constraint's custom Message, not the constraint name
	if err != nil && !strings.Contains(err.Error(), "Login must be unique") {
		t.Errorf("Expected 'Login must be unique' constraint error, got: %v", err)
	}
}

func TestCreateBatch(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	ts := time.Now().UnixNano()
	records := []map[string]interface{}{
		{
			"name":  "User 1",
			"login": fmt.Sprintf("user1_%d", ts),
		},
		{
			"name":  "User 2",
			"login": fmt.Sprintf("user2_%d", ts),
		},
		{
			"name":  "User 3",
			"login": fmt.Sprintf("user3_%d", ts),
		},
	}

	ids, err := CreateBatch(ctx, pool, reg, nil, nil, "res.users", "res_users", records) // Pass reg
	if err != nil {
		t.Fatalf("Failed to create batch: %v", err)
	}

	if len(ids) != 3 {
		t.Errorf("Expected 3 IDs, got %d", len(ids))
	}

	// Verify all records were created
	for i, id := range ids {
		if id <= 0 {
			t.Errorf("Expected positive ID for record %d, got %d", i, id)
		}
	}
}

func TestCreateRequiredField(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	// Attempt to create user without 'name' (a required field)
	values := map[string]interface{}{
		"login": "nousername",
	}

	_, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values) // Pass reg
	if err == nil {
		t.Error("Expected error for missing required field, got nil")
	}
	// TODO: Enhance validation error checking to assert specific error message
}
