package security

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"godo/internal/testutil"
)

// testCounter provides unique identifiers for test isolation
var testCounter int64

// uniqueModelName generates a unique model name for test isolation
func uniqueModelName(prefix string) string {
	return fmt.Sprintf("%s.%d.%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&testCounter, 1))
}

func TestCheckAccess(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueModelName("test.checkaccess")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create test group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Group "+modelName, "Test group for testing").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create test group: %v", err)
	}

	// Assign user to group
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to assign user to group: %v", err)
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

	// Create access right
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "test_access_"+modelName, modelID, groupID, true, true, false, false, true)
	if err != nil {
		t.Fatalf("Failed to create access right: %v", err)
	}

	// Load access rights
	err = service.LoadAccessRights(ctx)
	if err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}

	// Test read access (should have)
	hasAccess, err := service.CheckAccess(ctx, modelName, PermRead, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if !hasAccess {
		t.Error("User should have read access")
	}

	// Test write access (should have)
	hasAccess, err = service.CheckAccess(ctx, modelName, PermWrite, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if !hasAccess {
		t.Error("User should have write access")
	}

	// Test create access (should not have)
	hasAccess, err = service.CheckAccess(ctx, modelName, PermCreate, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if hasAccess {
		t.Error("User should not have create access")
	}
}

func TestCheckAccessNoRights(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueModelName("test.norights")

	// Create test user without any groups
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create model entry
	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model NoRights", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}
	_ = modelID // unused but kept for clarity

	// Load access rights
	err = service.LoadAccessRights(ctx)
	if err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}

	// Test access without any rights (should be denied by default)
	hasAccess, err := service.CheckAccess(ctx, modelName, PermRead, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if hasAccess {
		t.Error("User should not have access without rights")
	}
}

func TestSuperuserAccess(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)

	// Create admin user (ID 1 is typically admin)
	userID := int64(1)

	// Set superuser context
	ctx = WithSuperuser(ctx, true)

	// Test access as superuser (should have all access)
	hasAccess, err := service.CheckAccess(ctx, "any.model", PermRead, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if !hasAccess {
		t.Error("Superuser should have access to all models")
	}
}

func TestCheckAccessAllPermissions(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueModelName("test.allperms")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create test group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Full Access Group "+modelName, "Group with all permissions").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create test group: %v", err)
	}

	// Assign user to group
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to assign user to group: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model AllPerms", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create access right with all permissions
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "full_access_"+modelName, modelID, groupID, true, true, true, true, true)
	if err != nil {
		t.Fatalf("Failed to create access right: %v", err)
	}

	// Load access rights
	err = service.LoadAccessRights(ctx)
	if err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}

	// Test all permissions
	permissions := []Permission{PermRead, PermWrite, PermCreate, PermUnlink}
	for _, perm := range permissions {
		hasAccess, err := service.CheckAccess(ctx, modelName, perm, userID)
		if err != nil {
			t.Fatalf("Failed to check %v access: %v", perm, err)
		}
		if !hasAccess {
			t.Errorf("User should have %v access", perm)
		}
	}
}

func TestCheckAccessMultipleGroups(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueModelName("test.multigrp")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create two groups
	var group1ID, group2ID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Group 1 "+modelName, "First group").Scan(&group1ID)
	if err != nil {
		t.Fatalf("Failed to create group 1: %v", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Group 2 "+modelName, "Second group").Scan(&group2ID)
	if err != nil {
		t.Fatalf("Failed to create group 2: %v", err)
	}

	// Assign user to both groups
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2), ($1, $3)
	`, userID, group1ID, group2ID)
	if err != nil {
		t.Fatalf("Failed to assign user to groups: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model MultiGrp", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create access right for group 1 (read only)
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "group1_access_"+modelName, modelID, group1ID, true, false, false, false, true)
	if err != nil {
		t.Fatalf("Failed to create access right for group 1: %v", err)
	}

	// Create access right for group 2 (write only)
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "group2_access_"+modelName, modelID, group2ID, false, true, false, false, true)
	if err != nil {
		t.Fatalf("Failed to create access right for group 2: %v", err)
	}

	// Load access rights
	err = service.LoadAccessRights(ctx)
	if err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}

	// User should have read (from group 1) and write (from group 2)
	hasRead, err := service.CheckAccess(ctx, modelName, PermRead, userID)
	if err != nil {
		t.Fatalf("Failed to check read access: %v", err)
	}
	if !hasRead {
		t.Error("User should have read access from group 1")
	}

	hasWrite, err := service.CheckAccess(ctx, modelName, PermWrite, userID)
	if err != nil {
		t.Fatalf("Failed to check write access: %v", err)
	}
	if !hasWrite {
		t.Error("User should have write access from group 2")
	}
}

func TestCheckAccessInactiveRight(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueModelName("test.inactive")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create test group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Inactive Group "+modelName, "Group with inactive rights").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create test group: %v", err)
	}

	// Assign user to group
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to assign user to group: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model Inactive", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create inactive access right
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "inactive_access_"+modelName, modelID, groupID, true, true, true, true, false)
	if err != nil {
		t.Fatalf("Failed to create inactive access right: %v", err)
	}

	// Load access rights
	err = service.LoadAccessRights(ctx)
	if err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}

	// User should not have access (right is inactive)
	hasAccess, err := service.CheckAccess(ctx, modelName, PermRead, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if hasAccess {
		t.Error("User should not have access with inactive right")
	}
}

func TestCheckAccessInvalidUserID(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)

	// Test with invalid user ID (0 or negative)
	hasAccess, err := service.CheckAccess(ctx, "test.model", PermRead, 0)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if hasAccess {
		t.Error("Invalid user ID should not have access")
	}

	hasAccess, err = service.CheckAccess(ctx, "test.model", PermRead, -1)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}

	if hasAccess {
		t.Error("Negative user ID should not have access")
	}
}

func TestGetUserGroups(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create multiple groups
	var group1ID, group2ID, group3ID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Group A", "Group A").Scan(&group1ID)
	if err != nil {
		t.Fatalf("Failed to create group A: %v", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Group B", "Group B").Scan(&group2ID)
	if err != nil {
		t.Fatalf("Failed to create group B: %v", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Group C", "Group C").Scan(&group3ID)
	if err != nil {
		t.Fatalf("Failed to create group C: %v", err)
	}

	// Assign user to all groups
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2), ($1, $3), ($1, $4)
	`, userID, group1ID, group2ID, group3ID)
	if err != nil {
		t.Fatalf("Failed to assign user to groups: %v", err)
	}

	// Get user groups
	groups, err := service.GetUserGroups(ctx, userID)
	if err != nil {
		t.Fatalf("Failed to get user groups: %v", err)
	}

	if len(groups) != 3 {
		t.Errorf("Expected 3 groups, got %d", len(groups))
	}

	// Verify group names
	groupMap := make(map[string]bool)
	for _, group := range groups {
		groupMap[group] = true
	}

	if !groupMap["Group A"] || !groupMap["Group B"] || !groupMap["Group C"] {
		t.Error("User should be in all three groups")
	}
}

func TestGetUserGroupsNoGroups(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)

	// Create test user without groups
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Get user groups
	groups, err := service.GetUserGroups(ctx, userID)
	if err != nil {
		t.Fatalf("Failed to get user groups: %v", err)
	}

	if len(groups) != 0 {
		t.Errorf("Expected 0 groups, got %d", len(groups))
	}
}

func TestLoadAccessRights(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueModelName("test.load")

	// Create model entry
	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model Load", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create group
	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Group "+modelName, "Test").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Create access right
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "test_access_"+modelName, modelID, groupID, true, false, false, false, true)
	if err != nil {
		t.Fatalf("Failed to create access right: %v", err)
	}

	// Load access rights
	err = service.LoadAccessRights(ctx)
	if err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}

	// Verify rights were loaded (by checking access)
	// This is indirect verification, but LoadAccessRights doesn't return loaded count
	// We can verify by checking if the service can now check access
}

func TestReload(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueModelName("test.reload")

	// Create model entry
	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model Reload", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create group
	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Group "+modelName, "Test").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Create access right
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "test_access_"+modelName, modelID, groupID, true, false, false, false, true)
	if err != nil {
		t.Fatalf("Failed to create access right: %v", err)
	}

	// Reload security data
	err = service.Reload(ctx)
	if err != nil {
		t.Fatalf("Failed to reload: %v", err)
	}

	// Reload should succeed without error
}
