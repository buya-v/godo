package security

import (
	"context"
	"testing"

	"godo/internal/testutil"
)

func TestFieldAccessChecker(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer dbPool.Close()

	// Create test models
	_, err := dbPool.Exec(ctx, `
		INSERT INTO ir_model (name, model, state) VALUES
		('Partner', 'res.partner', 'manual'),
		('User', 'res.users', 'manual')
		ON CONFLICT (model) DO NOTHING
	`)
	if err != nil {
		t.Fatalf("Failed to create test models: %v", err)
	}

	// Get model IDs
	var partnerModelID, userModelID int64
	err = dbPool.QueryRow(ctx, `SELECT id FROM ir_model WHERE model = 'res.partner'`).Scan(&partnerModelID)
	if err != nil {
		t.Fatalf("Failed to get partner model ID: %v", err)
	}
	err = dbPool.QueryRow(ctx, `SELECT id FROM ir_model WHERE model = 'res.users'`).Scan(&userModelID)
	if err != nil {
		t.Fatalf("Failed to get user model ID: %v", err)
	}

	// Create test groups
	_, err = dbPool.Exec(ctx, `
		INSERT INTO res_groups (name) VALUES
		('Sales'),
		('Support')
		ON CONFLICT (name) DO NOTHING
	`)
	if err != nil {
		t.Fatalf("Failed to create test groups: %v", err)
	}

	// Get group IDs
	var salesGroupID, supportGroupID int64
	err = dbPool.QueryRow(ctx, `SELECT id FROM res_groups WHERE name = 'Sales'`).Scan(&salesGroupID)
	if err != nil {
		t.Fatalf("Failed to get sales group ID: %v", err)
	}
	err = dbPool.QueryRow(ctx, `SELECT id FROM res_groups WHERE name = 'Support'`).Scan(&supportGroupID)
	if err != nil {
		t.Fatalf("Failed to get support group ID: %v", err)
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
	_, err = dbPool.Exec(ctx, `
		INSERT INTO res_users (login, password, name, active)
		VALUES ('test_user', 'hashed_password', 'Test User', true)
		ON CONFLICT (login) DO NOTHING
	`)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	var testUserID int64
	err = dbPool.QueryRow(ctx, `SELECT id FROM res_users WHERE login = 'test_user'`).Scan(&testUserID)
	if err != nil {
		t.Fatalf("Failed to get test user ID: %v", err)
	}

	// Add user to Sales group
	_, err = dbPool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (gid, uid)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`, salesGroupID, testUserID)
	if err != nil {
		t.Fatalf("Failed to add user to Sales group: %v", err)
	}

	// Test 1: Sales group can read email field
	hasAccess, err := service.CheckFieldAccess(ctx, "res.partner", "email", PermRead, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected Sales group to have read access to email field")
	}

	// Test 2: Sales group cannot write email field
	hasAccess, err = service.CheckFieldAccess(ctx, "res.partner", "email", PermWrite, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if hasAccess {
		t.Error("Expected Sales group to NOT have write access to email field")
	}

	// Create another test user in Support group
	_, err = dbPool.Exec(ctx, `
		INSERT INTO res_users (login, password, name, active)
		VALUES ('test_user2', 'hashed_password', 'Test User 2', true)
		ON CONFLICT (login) DO NOTHING
	`)
	if err != nil {
		t.Fatalf("Failed to create test user 2: %v", err)
	}

	var testUser2ID int64
	err = dbPool.QueryRow(ctx, `SELECT id FROM res_users WHERE login = 'test_user2'`).Scan(&testUser2ID)
	if err != nil {
		t.Fatalf("Failed to get test user 2 ID: %v", err)
	}

	// Add user to Support group
	_, err = dbPool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (gid, uid)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`, supportGroupID, testUser2ID)
	if err != nil {
		t.Fatalf("Failed to add user to Support group: %v", err)
	}

	// Test 3: Support group cannot read email field
	hasAccess, err = service.CheckFieldAccess(ctx, "res.partner", "email", PermRead, testUser2ID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if hasAccess {
		t.Error("Expected Support group to NOT have read access to email field")
	}

	// Test 4: Sales group can read and write phone field
	hasAccess, err = service.CheckFieldAccess(ctx, "res.partner", "phone", PermRead, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected Sales group to have read access to phone field")
	}

	hasAccess, err = service.CheckFieldAccess(ctx, "res.partner", "phone", PermWrite, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected Sales group to have write access to phone field")
	}

	// Test 5: Field without restrictions should be accessible (default permissive)
	hasAccess, err = service.CheckFieldAccess(ctx, "res.partner", "name", PermRead, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected field without restrictions to be accessible")
	}

	// Test 6: Get accessible fields
	allFields := []string{"name", "email", "phone", "address"}
	accessibleFields, err := service.GetAccessibleFields(ctx, "res.partner", PermRead, testUserID, allFields)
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
