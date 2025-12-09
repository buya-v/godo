package operations

import (
	"context"
	"testing"
	"time"

	"github.com/odoo-core/platform/internal/orm/constraint"
	"github.com/odoo-core/platform/internal/testutil"
)

func TestCreate(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Test creating a user
	values := map[string]interface{}{
		"name":     "Test User",
		"login":    "testuser",
		"email":    "test@example.com",
		"password": "password123",
		"active":   true,
	}

	id, err := Create(ctx, pool, nil, nil, nil, "res.users", "res_users", values)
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

	values := map[string]interface{}{
		"name":  "Test User",
		"login": "testuser2",
	}

	id, err := Create(ctx, pool, nil, nil, nil, "res.users", "res_users", values)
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

func TestCreateWithConstraints(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	validator := constraint.NewValidator(pool)

	// Add unique constraint on login
	validator.AddConstraint("res.users", &constraint.Constraint{
		Name:   "unique_login",
		Type:   constraint.TypeUnique,
		Fields: []string{"login"},
		Message: "Login must be unique",
	})

	// Create first user
	values1 := map[string]interface{}{
		"name":  "User 1",
		"login": "uniqueuser",
	}

	id1, err := Create(ctx, pool, nil, nil, validator, "res.users", "res_users", values1)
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

	_, err = Create(ctx, pool, nil, nil, validator, "res.users", "res_users", values2)
	if err == nil {
		t.Error("Expected error for duplicate login, got nil")
	}
}

func TestCreateBatch(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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

	ids, err := CreateBatch(ctx, pool, nil, nil, nil, "res.users", "res_users", records)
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

