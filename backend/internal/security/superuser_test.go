package security

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"godo/internal/testutil"
)

// superuserTestCounter provides unique identifiers for test isolation
var superuserTestCounter int64

// uniqueSuperuserModelName generates a unique model name for test isolation
func uniqueSuperuserModelName(prefix string) string {
	return fmt.Sprintf("%s.%d.%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&superuserTestCounter, 1))
}

func TestIsUserSuperuser(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Initially, user should not be superuser
	isSuperuser, err := service.IsUserSuperuser(ctx, userID)
	if err != nil {
		t.Fatalf("Failed to check superuser status: %v", err)
	}

	if isSuperuser {
		t.Error("New user should not be superuser by default")
	}

	// Set user as superuser
	_, err = pool.Exec(ctx, `
		UPDATE res_users SET is_superuser = true WHERE id = $1
	`, userID)
	if err != nil {
		t.Fatalf("Failed to set superuser flag: %v", err)
	}

	// Check again
	isSuperuser, err = service.IsUserSuperuser(ctx, userID)
	if err != nil {
		t.Fatalf("Failed to check superuser status: %v", err)
	}

	if !isSuperuser {
		t.Error("User should be superuser after setting flag")
	}
}

func TestSuperuserBypassAccessCheck(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueSuperuserModelName("test.model")

	// Create superuser
	userID := testutil.GetTestUserID(ctx, pool, t)
	_, err := pool.Exec(ctx, `
		UPDATE res_users SET is_superuser = true WHERE id = $1
	`, userID)
	if err != nil {
		t.Fatalf("Failed to set superuser flag: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Superuser should have access even without explicit permissions
	hasAccess, err := service.CheckAccess(ctx, modelName, PermRead, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if !hasAccess {
		t.Error("Superuser should have access even without explicit permissions")
	}

	hasAccess, err = service.CheckAccess(ctx, modelName, PermWrite, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if !hasAccess {
		t.Error("Superuser should have write access even without explicit permissions")
	}

	hasAccess, err = service.CheckAccess(ctx, modelName, PermCreate, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if !hasAccess {
		t.Error("Superuser should have create access even without explicit permissions")
	}

	hasAccess, err = service.CheckAccess(ctx, modelName, PermUnlink, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if !hasAccess {
		t.Error("Superuser should have unlink access even without explicit permissions")
	}
}

func TestNonSuperuserAccessCheck(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueSuperuserModelName("test.model")

	// Create non-superuser
	userID := testutil.GetTestUserID(ctx, pool, t)
	_, err := pool.Exec(ctx, `
		UPDATE res_users SET is_superuser = false WHERE id = $1
	`, userID)
	if err != nil {
		t.Fatalf("Failed to set superuser flag: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Non-superuser without permissions should not have access
	hasAccess, err := service.CheckAccess(ctx, modelName, PermRead, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if hasAccess {
		t.Error("Non-superuser without permissions should not have access")
	}
}

func TestSuperuserWithContext(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)

	// Create superuser
	userID := testutil.GetTestUserID(ctx, pool, t)
	_, err := pool.Exec(ctx, `
		UPDATE res_users SET is_superuser = true WHERE id = $1
	`, userID)
	if err != nil {
		t.Fatalf("Failed to set superuser flag: %v", err)
	}

	// Add user ID to context
	ctx = WithUserID(ctx, userID)
	ctx = WithSecurityService(ctx, service)

	// IsSuperuser only checks context flag, not database
	// To check database superuser status, use service.IsUserSuperuser
	isSuperuser, err := service.IsUserSuperuser(ctx, userID)
	if err != nil {
		t.Fatalf("Failed to check superuser status: %v", err)
	}
	if !isSuperuser {
		t.Error("IsUserSuperuser should return true for superuser in database")
	}

	// Check that context flag works with IsSuperuser
	ctx = WithSuperuser(ctx, true)
	if !IsSuperuser(ctx) {
		t.Error("IsSuperuser should return true when set in context")
	}
}

