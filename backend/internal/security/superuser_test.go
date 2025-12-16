package security

import (
	"context"
	"testing"

	"github.com/odoo-core/platform/internal/testutil"
)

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
	`, "test.model", "Test Model", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Superuser should have access even without explicit permissions
	hasAccess, err := service.CheckAccess(ctx, "test.model", PermRead, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if !hasAccess {
		t.Error("Superuser should have access even without explicit permissions")
	}

	hasAccess, err = service.CheckAccess(ctx, "test.model", PermWrite, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if !hasAccess {
		t.Error("Superuser should have write access even without explicit permissions")
	}

	hasAccess, err = service.CheckAccess(ctx, "test.model", PermCreate, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if !hasAccess {
		t.Error("Superuser should have create access even without explicit permissions")
	}

	hasAccess, err = service.CheckAccess(ctx, "test.model", PermUnlink, userID)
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
	`, "test.model", "Test Model", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Non-superuser without permissions should not have access
	hasAccess, err := service.CheckAccess(ctx, "test.model", PermRead, userID)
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

	// Check IsSuperuser function
	if !IsSuperuser(ctx) {
		t.Error("IsSuperuser should return true for superuser in context")
	}

	// Check that superuser bypass works in context
	ctx = WithSuperuser(ctx, true)
	if !IsSuperuser(ctx) {
		t.Error("IsSuperuser should return true when set in context")
	}
}

