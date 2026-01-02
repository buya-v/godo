package operations

import (
	"context"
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
	values := map[string]interface{}{
		"name":     "Test User",
		"login":    "testuser",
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

	if login != "testuser" {
		t.Errorf("Expected login 'testuser', got '%s'", login)
	}
}

func TestCreateWithTimestamps(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	values := map[string]interface{}{
		"name":  "Test User",
		"login": "testuser2",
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

	values := map[string]interface{}{
		"name":     "CF User",
		"login":    "cf_user",
		"email":    "cf@test.com",
		"password": "password",
	}

	id, err := Create(ctx, pool, reg, computed.NewRecomputeManager(pool), constraint.NewValidator(pool), "res.users", "res_users", values)
	if err != nil {
		t.Fatalf("Failed to create with computed field: %v", err)
	}

	var displayName string
	if err := pool.QueryRow(ctx, "SELECT display_name FROM res_users WHERE id = $1", id).Scan(&displayName); err != nil {
		t.Fatalf("Failed to read display_name: %v", err)
	}

	if displayName != "CF User <cf@test.com>" {
		t.Fatalf("Expected display_name to be computed, got %q", displayName)
	}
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

	// Create first user
	values1 := map[string]interface{}{
		"name":  "User 1",
		"login": "uniqueuser",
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
		"login": "uniqueuser", // Duplicate login
	}

	_, err = Create(ctx, pool, reg, nil, validator, "res.users", "res_users", values2) // Pass reg
	if err == nil {
		t.Error("Expected error for duplicate login, got nil")
	}
	if err != nil && !strings.Contains(err.Error(), "unique_login") {
		t.Errorf("Expected unique_login constraint error, got: %v", err)
	}
}

func TestCreateBatch(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	records := []map[string]interface{}{
		{
			"name":  "User 1",
			"login": "user1",
		},
		{
			"name":  "User 2",
			"login": "user2",
		},
		{
			"name":  "User 3",
			"login": "user3",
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
