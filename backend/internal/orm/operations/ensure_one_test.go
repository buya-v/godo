package operations

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	dom "godo/internal/orm/domain"
	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestEnsureOne(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	reg := registry.GetRegistry()

	// Create test user with unique name
	ts := time.Now().UnixNano()
	testName := fmt.Sprintf("EnsureOneTestUser_%d", ts)
	testLogin := fmt.Sprintf("ensureonetest_%d", ts)
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, testName, testLogin, "ensureone@test.com", "password", true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Test 1: EnsureOne with exactly one match (should succeed)
	domain := dom.Domain{
		[]interface{}{"name", "=", testName},
	}

	id, err := EnsureOne(ctx, pool, reg, "res.users", "res_users", domain)
	if err != nil {
		t.Fatalf("Failed to ensure one: %v", err)
	}

	if id <= 0 {
		t.Error("Expected valid ID, got 0 or negative")
	}

	// Verify the ID is correct
	var name string
	err = pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", id).Scan(&name)
	if err != nil {
		t.Fatalf("Failed to verify ID: %v", err)
	}

	if name != testName {
		t.Errorf("Expected name '%s', got '%s'", testName, name)
	}

	// Test 2: EnsureOne with zero matches (should fail)
	domain2 := dom.Domain{
		[]interface{}{"name", "=", "NonExistentUser"},
	}

	_, err = EnsureOne(ctx, pool, reg, "res.users", "res_users", domain2)
	if err == nil {
		t.Error("Expected error for zero matches, got nil")
	}
	if err != nil && !contains(err.Error(), "got 0") {
		t.Errorf("Expected error message about 0 records, got: %v", err)
	}

	// Test 3: EnsureOne with multiple matches (should fail)
	// Create another user with a common name
	commonName := "CommonNameUser"
	_, err = pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, commonName, fmt.Sprintf("common1_%d", ts), "common1@test.com", "password", true)
	if err != nil {
		t.Fatalf("Failed to create second test user: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, commonName, fmt.Sprintf("common2_%d", ts), "common2@test.com", "password", true)
	if err != nil {
		t.Fatalf("Failed to create third test user: %v", err)
	}

	domain3 := dom.Domain{
		[]interface{}{"name", "=", commonName},
	}

	_, err = EnsureOne(ctx, pool, reg, "res.users", "res_users", domain3)
	if err == nil {
		t.Error("Expected error for multiple matches, got nil")
	}
	if err != nil && !contains(err.Error(), "got 2") {
		t.Errorf("Expected error message about 2 records, got: %v", err)
	}
}

func TestEnsureOneRead(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user with unique name
	ts := time.Now().UnixNano()
	testName := fmt.Sprintf("EnsureOneReadTestUser_%d", ts)
	testLogin := fmt.Sprintf("ensureonereadtest_%d", ts)
	testEmail := "ensureoneread@test.com"
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, testName, testLogin, testEmail, "password", true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Test EnsureOneRead with exactly one match
	domain := dom.Domain{
		[]interface{}{"name", "=", testName},
	}

	record, err := EnsureOneRead(ctx, pool, reg, "res.users", "res_users", domain, []string{"name", "login", "email"})
	if err != nil {
		t.Fatalf("Failed to ensure one read: %v", err)
	}

	if record == nil {
		t.Fatal("Expected record, got nil")
	}

	if record["name"] != testName {
		t.Errorf("Expected name '%s', got '%v'", testName, record["name"])
	}

	if record["login"] != testLogin {
		t.Errorf("Expected login '%s', got '%v'", testLogin, record["login"])
	}

	if record["email"] != testEmail {
		t.Errorf("Expected email '%s', got '%v'", testEmail, record["email"])
	}
}

// Helper function to check if a string contains a substring
func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}

func TestEnsureOneEmptyDomain(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()

	// Create multiple users so empty domain returns more than one
	testutil.GetTestUserID(ctx, pool, t)
	testutil.GetTestUserID(ctx, pool, t)

	// EnsureOne with empty domain should fail (multiple records)
	_, err := EnsureOne(ctx, pool, reg, "res.users", "res_users", dom.Domain{})
	if err == nil {
		t.Error("Expected error for multiple matches, got nil")
	}
}

func TestEnsureOneReadWithZeroMatches(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Test EnsureOneRead with zero matches (should fail)
	domain := dom.Domain{
		[]interface{}{"name", "=", "NonExistentUserForRead"},
	}

	_, err := EnsureOneRead(ctx, pool, reg, "res.users", "res_users", domain, nil)
	if err == nil {
		t.Error("Expected error for zero matches, got nil")
	}
}

// Test CheckBulkLimit

func TestCheckBulkLimitValid(t *testing.T) {
	// Under limit should pass
	err := CheckBulkLimit(500)
	if err != nil {
		t.Errorf("CheckBulkLimit(500) should not error: %v", err)
	}
}

func TestCheckBulkLimitAtLimit(t *testing.T) {
	// At limit should pass
	err := CheckBulkLimit(1000)
	if err != nil {
		t.Errorf("CheckBulkLimit(1000) should not error: %v", err)
	}
}

func TestCheckBulkLimitExceeded(t *testing.T) {
	// Over limit should fail
	err := CheckBulkLimit(1001)
	if err == nil {
		t.Error("CheckBulkLimit(1001) should return error")
	}
}

func TestCheckBulkLimitZero(t *testing.T) {
	// Zero should pass
	err := CheckBulkLimit(0)
	if err != nil {
		t.Errorf("CheckBulkLimit(0) should not error: %v", err)
	}
}

func TestCheckBulkLimitNegative(t *testing.T) {
	// Negative should pass (no limit check for negative)
	err := CheckBulkLimit(-1)
	if err != nil {
		t.Errorf("CheckBulkLimit(-1) should not error: %v", err)
	}
}

func TestEnsureOneNilRegistry(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user with unique name
	ts := time.Now().UnixNano()
	testName := fmt.Sprintf("NilRegTest_%d", ts)
	testLogin := fmt.Sprintf("nilreg_%d", ts)
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, testName, testLogin, "nilreg@test.com", "password", true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// EnsureOne with nil registry should still work
	domain := dom.Domain{
		[]interface{}{"name", "=", testName},
	}

	id, err := EnsureOne(ctx, pool, nil, "res.users", "res_users", domain)
	if err != nil {
		t.Fatalf("EnsureOne with nil registry should work: %v", err)
	}

	if id <= 0 {
		t.Error("Expected positive ID")
	}
}

func TestEnsureOneReadWithNilFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	ts := time.Now().UnixNano()
	testName := fmt.Sprintf("NilFieldsTest_%d", ts)
	testLogin := fmt.Sprintf("nilfields_%d", ts)
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, testName, testLogin, "nilfields@test.com", "password", true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// EnsureOneRead with nil fields should return all fields
	domain := dom.Domain{
		[]interface{}{"name", "=", testName},
	}

	record, err := EnsureOneRead(ctx, pool, reg, "res.users", "res_users", domain, nil)
	if err != nil {
		t.Fatalf("EnsureOneRead with nil fields failed: %v", err)
	}

	if record == nil {
		t.Fatal("Expected record, got nil")
	}

	// Should have at least the basic fields
	if record["name"] == nil {
		t.Error("Expected name field")
	}
	if record["login"] == nil {
		t.Error("Expected login field")
	}
}

func TestEnsureOneReadWithMultipleMatches(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create multiple users with same prefix
	ts := time.Now().UnixNano()
	sharedName := fmt.Sprintf("SharedName_%d", ts)
	for i := 0; i < 3; i++ {
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, password, active)
			VALUES ($1, $2, $3, $4, $5)
		`, sharedName, fmt.Sprintf("shared_%d_%d", ts, i), fmt.Sprintf("shared%d@test.com", i), "password", true)
		if err != nil {
			t.Fatalf("Failed to create test user: %v", err)
		}
	}

	// EnsureOneRead with multiple matches should fail
	domain := dom.Domain{
		[]interface{}{"name", "=", sharedName},
	}

	_, err := EnsureOneRead(ctx, pool, reg, "res.users", "res_users", domain, nil)
	if err == nil {
		t.Error("Expected error for multiple matches")
	}
	// Just verify error mentions it's not a singleton - the count may vary
	if err != nil && !contains(err.Error(), "got") {
		t.Errorf("Expected error about record count, got: %v", err)
	}
}

func TestCheckBulkLimitLargeValue(t *testing.T) {
	// Much larger than limit should fail
	err := CheckBulkLimit(10000)
	if err == nil {
		t.Error("CheckBulkLimit(10000) should return error")
	}
	if err != nil && !contains(err.Error(), "bulk") {
		t.Errorf("Expected 'bulk' in error message, got: %v", err)
	}
}

