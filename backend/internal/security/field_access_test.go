package security

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"godo/internal/testutil"
)

// fieldAccessTestCounter provides unique identifiers for test isolation
var fieldAccessTestCounter int64

// uniqueFieldAccessModelName generates a unique model name for test isolation
func uniqueFieldAccessModelName(prefix string) string {
	return fmt.Sprintf("%s.%d.%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&fieldAccessTestCounter, 1))
}

func TestFieldAccessChecker(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer dbPool.Close()

	partnerModel := uniqueFieldAccessModelName("res.partner")
	userModel := uniqueFieldAccessModelName("res.users")
	suffix := fmt.Sprintf("_%d", time.Now().UnixNano())

	// Create test models
	var partnerModelID, userModelID int64
	err := dbPool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state) VALUES
		($1, $2, 'manual')
		RETURNING id
	`, "Partner "+suffix, partnerModel).Scan(&partnerModelID)
	if err != nil {
		t.Fatalf("Failed to create partner model: %v", err)
	}

	err = dbPool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state) VALUES
		($1, $2, 'manual')
		RETURNING id
	`, "User "+suffix, userModel).Scan(&userModelID)
	if err != nil {
		t.Fatalf("Failed to create user model: %v", err)
	}

	// Create test groups with unique names
	var salesGroupID, supportGroupID int64
	err = dbPool.QueryRow(ctx, `
		INSERT INTO res_groups (name) VALUES ($1) RETURNING id
	`, "Sales"+suffix).Scan(&salesGroupID)
	if err != nil {
		t.Fatalf("Failed to create Sales group: %v", err)
	}

	err = dbPool.QueryRow(ctx, `
		INSERT INTO res_groups (name) VALUES ($1) RETURNING id
	`, "Support"+suffix).Scan(&supportGroupID)
	if err != nil {
		t.Fatalf("Failed to create Support group: %v", err)
	}

	// Create field-level access rights
	_, err = dbPool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES
		($1, 'email', $2, true, false, false, true),
		($1, 'phone', $2, true, true, true, true),
		($1, 'email', $3, false, false, false, true)
	`, partnerModelID, salesGroupID, supportGroupID)
	if err != nil {
		t.Fatalf("Failed to create field access rights: %v", err)
	}

	// Create security service and load field access rights
	service := NewService(dbPool)
	if err := service.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	// Create a test user in Sales group
	testUserID := testutil.GetTestUserID(ctx, dbPool, t)

	// Add user to Sales group
	_, err = dbPool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (gid, uid)
		VALUES ($1, $2)
	`, salesGroupID, testUserID)
	if err != nil {
		t.Fatalf("Failed to add user to Sales group: %v", err)
	}

	// Test 1: Sales group can read email field
	hasAccess, err := service.CheckFieldAccess(ctx, partnerModel, "email", PermRead, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected Sales group to have read access to email field")
	}

	// Test 2: Sales group cannot write email field
	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "email", PermWrite, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if hasAccess {
		t.Error("Expected Sales group to NOT have write access to email field")
	}

	// Create another test user in Support group
	testUser2ID := testutil.GetTestUserID(ctx, dbPool, t)

	// Add user to Support group
	_, err = dbPool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (gid, uid)
		VALUES ($1, $2)
	`, supportGroupID, testUser2ID)
	if err != nil {
		t.Fatalf("Failed to add user to Support group: %v", err)
	}

	// Test 3: Support group cannot read email field
	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "email", PermRead, testUser2ID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if hasAccess {
		t.Error("Expected Support group to NOT have read access to email field")
	}

	// Test 4: Sales group can read and write phone field
	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "phone", PermRead, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected Sales group to have read access to phone field")
	}

	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "phone", PermWrite, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected Sales group to have write access to phone field")
	}

	// Test 5: Field without restrictions should be accessible (default permissive)
	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "name", PermRead, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected field without restrictions to be accessible")
	}

	// Test 6: Get accessible fields
	allFields := []string{"name", "email", "phone", "address"}
	accessibleFields, err := service.GetAccessibleFields(ctx, partnerModel, PermRead, testUserID, allFields)
	if err != nil {
		t.Fatalf("Failed to get accessible fields: %v", err)
	}

	// Should include name (no restriction), email (allowed), phone (allowed)
	// Should exclude address if there's a restriction, but since there isn't, it should be included
	expectedFields := map[string]bool{
		"name":    true,
		"email":   true,
		"phone":   true,
		"address": true, // No restriction, so accessible
	}

	for _, field := range accessibleFields {
		if !expectedFields[field] {
			t.Errorf("Unexpected accessible field: %s", field)
		}
		delete(expectedFields, field)
	}

	// Check that all expected fields were found
	for field := range expectedFields {
		t.Errorf("Expected accessible field not found: %s", field)
	}
}

func TestFieldAccessWithSuperuser(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer dbPool.Close()

	service := NewService(dbPool)

	// Create a context with superuser flag
	ctx = WithSuperuser(ctx, true)

	// Superuser should have access to all fields
	// Note: WithSuperuser sets the context, so userID doesn't matter
	hasAccess, err := service.CheckFieldAccess(ctx, "res.partner", "email", PermRead, 1)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected superuser to have access to all fields")
	}
}

func TestFieldAccessWithInvalidUser(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer dbPool.Close()

	service := NewService(dbPool)

	// Invalid user ID should be denied
	hasAccess, err := service.CheckFieldAccess(ctx, "res.partner", "email", PermRead, 0)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if hasAccess {
		t.Error("Expected invalid user to be denied access")
	}
}
