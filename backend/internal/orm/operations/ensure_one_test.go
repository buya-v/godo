package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	dom "godo/internal/orm/domain"
	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestEnsureOne_NoRecords(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Search for non-existent record
	domain := dom.Domain{
		[]interface{}{"login", "=", "nonexistent_user_xyz_123"},
	}

	_, err := EnsureOne(ctx, pool, reg, "res.users", "res_users", domain)
	if err == nil {
		t.Fatal("expected error for no records, got nil")
	}

	expectedMsg := "expected singleton"
	if !contains(err.Error(), expectedMsg) {
		t.Errorf("expected error to contain %q, got %q", expectedMsg, err.Error())
	}
}

func TestEnsureOne_OneRecord(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create a unique user
	ts := time.Now().UnixNano()
	login := fmt.Sprintf("ensure_one_test_%d", ts)

	var userID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('Ensure One Test', $1, 'ensure@test.com', 'pass', true)
		RETURNING id
	`, login).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Search for the single record
	domain := dom.Domain{
		[]interface{}{"login", "=", login},
	}

	foundID, err := EnsureOne(ctx, pool, reg, "res.users", "res_users", domain)
	if err != nil {
		t.Fatalf("EnsureOne failed: %v", err)
	}

	if foundID != userID {
		t.Errorf("expected ID %d, got %d", userID, foundID)
	}
}

func TestEnsureOne_MultipleRecords(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create multiple users with same email pattern
	ts := time.Now().UnixNano()
	email := fmt.Sprintf("multi_%d@test.com", ts)

	for i := 0; i < 3; i++ {
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, password, active)
			VALUES ($1, $2, $3, 'pass', true)
		`, fmt.Sprintf("Multi User %d", i), fmt.Sprintf("multi_%d_%d", ts, i), email)
		if err != nil {
			t.Fatalf("Failed to create user %d: %v", i, err)
		}
	}

	// Search with domain that matches multiple records
	domain := dom.Domain{
		[]interface{}{"email", "=", email},
	}

	_, err := EnsureOne(ctx, pool, reg, "res.users", "res_users", domain)
	if err == nil {
		t.Fatal("expected error for multiple records, got nil")
	}

	expectedMsg := "expected singleton"
	if !contains(err.Error(), expectedMsg) {
		t.Errorf("expected error to contain %q, got %q", expectedMsg, err.Error())
	}
}

func TestEnsureOneRead_Success(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create a unique user
	ts := time.Now().UnixNano()
	login := fmt.Sprintf("ensure_read_%d", ts)
	name := "Ensure Read Test"

	var userID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, 'ensure_read@test.com', 'pass', true)
		RETURNING id
	`, name, login).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Search and read the single record
	domain := dom.Domain{
		[]interface{}{"login", "=", login},
	}

	record, err := EnsureOneRead(ctx, pool, reg, "res.users", "res_users", domain, []string{"id", "name", "login"})
	if err != nil {
		t.Fatalf("EnsureOneRead failed: %v", err)
	}

	if record["name"] != name {
		t.Errorf("expected name %q, got %q", name, record["name"])
	}
	if record["login"] != login {
		t.Errorf("expected login %q, got %q", login, record["login"])
	}
}

func TestEnsureOneRead_NoRecords(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	domain := dom.Domain{
		[]interface{}{"login", "=", "nonexistent_xyz_123"},
	}

	_, err := EnsureOneRead(ctx, pool, reg, "res.users", "res_users", domain, []string{"id", "name"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestEnsureOne_EmptyDomain(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Empty domain matches all records - should fail if there are multiple users
	domain := dom.Domain{}

	_, err := EnsureOne(ctx, pool, reg, "res.users", "res_users", domain)
	// This will either succeed (if only 1 user) or fail (if multiple users exist)
	// Just testing that it doesn't panic
	t.Logf("EnsureOne with empty domain result: %v", err)
}

// Helper function
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
