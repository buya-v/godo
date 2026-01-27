package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	dom "godo/internal/orm/domain"
	"godo/internal/orm/registry"
	"godo/internal/security"
	"godo/internal/testutil"
)

func TestEnsureOneNoRecords(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Search for non-existent records
	domain := dom.Domain{[]interface{}{"name", "=", "nonexistent_record_12345"}}

	_, err := EnsureOne(ctx, pool, nil, "res.users", "res_users", domain)
	if err == nil {
		t.Error("EnsureOne should error when no records found")
	}
	if err != nil && !contains(err.Error(), "got 0") {
		t.Errorf("Error should mention 'got 0', got: %v", err)
	}
}

func TestEnsureOneMultipleRecords(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create multiple users with the same prefix
	ts := time.Now().UnixNano()
	prefix := fmt.Sprintf("ensure_multi_%d", ts)

	pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, 'em1@test.com', 'pass', true)
	`, prefix+"_user1", prefix+"_login1")

	pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, 'em2@test.com', 'pass', true)
	`, prefix+"_user2", prefix+"_login2")

	// Search for records matching prefix
	domain := dom.Domain{[]interface{}{"name", "like", prefix + "%"}}

	_, err := EnsureOne(ctx, pool, nil, "res.users", "res_users", domain)
	if err == nil {
		t.Error("EnsureOne should error when multiple records found")
	}
	if err != nil && !contains(err.Error(), "got 2") {
		t.Logf("Error message: %v", err)
	}
}

func TestEnsureOneExactlyOne(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a single user with unique name
	ts := time.Now().UnixNano()
	login := fmt.Sprintf("ensure_one_%d", ts)
	name := fmt.Sprintf("EnsureOne Test %d", ts)

	var userID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, 'eo@test.com', 'pass', true)
		RETURNING id
	`, name, login).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Search for the single record
	domain := dom.Domain{[]interface{}{"id", "=", userID}}

	id, err := EnsureOne(ctx, pool, nil, "res.users", "res_users", domain)
	if err != nil {
		t.Fatalf("EnsureOne should succeed for single record: %v", err)
	}
	if id != userID {
		t.Errorf("Expected ID %d, got %d", userID, id)
	}
}

func TestEnsureOneWithSuperuser(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create security context with superuser
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, 1)
	ctx = security.WithSuperuser(ctx, true)

	domain := dom.Domain{[]interface{}{"id", "=", userID}}

	id, err := EnsureOne(ctx, pool, nil, "res.users", "res_users", domain)
	if err != nil {
		t.Fatalf("EnsureOne with superuser should succeed: %v", err)
	}
	if id != userID {
		t.Errorf("Expected ID %d, got %d", userID, id)
	}
}

func TestEnsureOneReadSuccess(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	domain := dom.Domain{[]interface{}{"id", "=", userID}}

	record, err := EnsureOneRead(ctx, pool, reg, "res.users", "res_users", domain, []string{"id", "name"})
	if err != nil {
		t.Fatalf("EnsureOneRead should succeed: %v", err)
	}
	if record["id"] == nil {
		t.Error("Record should have 'id' field")
	}
}

func TestEnsureOneReadNoRecords(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	domain := dom.Domain{[]interface{}{"name", "=", "nonexistent_ensure_read_12345"}}

	_, err := EnsureOneRead(ctx, pool, nil, "res.users", "res_users", domain, []string{"id", "name"})
	if err == nil {
		t.Error("EnsureOneRead should error when no records found")
	}
}

func TestEnsureOneWithSecurityServiceNotSuperuser(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create security context with security service but NOT superuser
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, userID)
	ctx = security.WithSuperuser(ctx, false)

	domain := dom.Domain{[]interface{}{"id", "=", userID}}

	// This should trigger the security check path
	id, err := EnsureOne(ctx, pool, nil, "res.users", "res_users", domain)
	// The error or success depends on access rules, but we're testing that the code path runs
	if err != nil {
		t.Logf("EnsureOne with security check returned: %v", err)
	} else {
		if id != userID {
			t.Errorf("Expected ID %d, got %d", userID, id)
		}
	}
}

func TestExistsBasic(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Test with existing records
	domain := dom.Domain{[]interface{}{"id", ">", 0}}
	exists, err := Exists(ctx, pool, "res.users", "res_users", domain)
	if err != nil {
		t.Fatalf("Exists failed: %v", err)
	}
	if !exists {
		t.Error("Exists should return true when records exist")
	}
}

func TestExistsNoRecords(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Test with non-existent records
	domain := dom.Domain{[]interface{}{"name", "=", "nonexistent_record_xyz_12345"}}
	exists, err := Exists(ctx, pool, "res.users", "res_users", domain)
	if err != nil {
		t.Fatalf("Exists failed: %v", err)
	}
	if exists {
		t.Error("Exists should return false when no records match")
	}
}

func TestExistsWithSecurityService(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create security context with security service but NOT superuser
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, userID)
	ctx = security.WithSuperuser(ctx, false)

	domain := dom.Domain{[]interface{}{"id", "=", userID}}

	// This should trigger the security check path in Exists
	exists, err := Exists(ctx, pool, "res.users", "res_users", domain)
	// The result depends on rules, but we're testing the code path
	t.Logf("Exists with security service: exists=%v, err=%v", exists, err)
}

func TestExistsWithSuperuser(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create security context with superuser
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, 1)
	ctx = security.WithSuperuser(ctx, true)

	domain := dom.Domain{[]interface{}{"id", "=", userID}}

	exists, err := Exists(ctx, pool, "res.users", "res_users", domain)
	if err != nil {
		t.Fatalf("Exists with superuser failed: %v", err)
	}
	if !exists {
		t.Error("Exists should return true for existing user")
	}
}

