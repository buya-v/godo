package security

import (
	"context"
	"testing"

	"godo/internal/testutil"
)

// TestAccessRightsDifferentGroups tests access rights with different user groups
// and verifies that permissions are correctly applied based on group membership
func TestAccessRightsDifferentGroups(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)

	// Create two users
	user1ID := testutil.GetTestUserID(ctx, pool, t)
	user2ID := testutil.GetTestUserID(ctx, pool, t)

	// Create two groups with different permissions
	var group1ID, group2ID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Read Only Group", "Group with read-only access").Scan(&group1ID)
	if err != nil {
		t.Fatalf("Failed to create group 1: %v", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Write Group", "Group with write access").Scan(&group2ID)
	if err != nil {
		t.Fatalf("Failed to create group 2: %v", err)
	}

	// Assign user1 to read-only group
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, user1ID, group1ID)
	if err != nil {
		t.Fatalf("Failed to assign user1 to group1: %v", err)
	}

	// Assign user2 to write group
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, user2ID, group2ID)
	if err != nil {
		t.Fatalf("Failed to assign user2 to group2: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "test.different.groups", "Test Model Different Groups", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create access right for group1 (read only)
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "read_only_access", modelID, group1ID, true, false, false, false, true)
	if err != nil {
		t.Fatalf("Failed to create access right for group1: %v", err)
	}

	// Create access right for group2 (write)
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "write_access", modelID, group2ID, true, true, false, false, true)
	if err != nil {
		t.Fatalf("Failed to create access right for group2: %v", err)
	}

	// Load access rights
	err = service.LoadAccessRights(ctx)
	if err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}

	// Test user1 (read-only group)
	hasRead, err := service.CheckAccess(ctx, "test.different.groups", PermRead, user1ID)
	if err != nil {
		t.Fatalf("Failed to check read access for user1: %v", err)
	}
	if !hasRead {
		t.Error("User1 should have read access")
	}

	hasWrite, err := service.CheckAccess(ctx, "test.different.groups", PermWrite, user1ID)
	if err != nil {
		t.Fatalf("Failed to check write access for user1: %v", err)
	}
	if hasWrite {
		t.Error("User1 should not have write access")
	}

	// Test user2 (write group)
	hasRead, err = service.CheckAccess(ctx, "test.different.groups", PermRead, user2ID)
	if err != nil {
		t.Fatalf("Failed to check read access for user2: %v", err)
	}
	if !hasRead {
		t.Error("User2 should have read access")
	}

	hasWrite, err = service.CheckAccess(ctx, "test.different.groups", PermWrite, user2ID)
	if err != nil {
		t.Fatalf("Failed to check write access for user2: %v", err)
	}
	if !hasWrite {
		t.Error("User2 should have write access")
	}
}

// TestAccessRightsNoGroupAccess tests that users without group access are denied
func TestAccessRightsNoGroupAccess(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)

	// Create user without any groups
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Restricted Group", "Restricted group").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "test.no.group.access", "Test Model No Group Access", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create access right for the group (user is NOT in this group)
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "restricted_access", modelID, groupID, true, true, true, true, true)
	if err != nil {
		t.Fatalf("Failed to create access right: %v", err)
	}

	// Load access rights
	err = service.LoadAccessRights(ctx)
	if err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}

	// User should not have access (not in the group)
	hasAccess, err := service.CheckAccess(ctx, "test.no.group.access", PermRead, userID)
	if err != nil {
		t.Fatalf("Failed to check access: %v", err)
	}
	if hasAccess {
		t.Error("User should not have access without group membership")
	}
}

// TestAccessRightsMultipleModels tests access rights across different models
func TestAccessRightsMultipleModels(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)

	// Create user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Multi Model Group", "Group with access to multiple models").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Assign user to group
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to assign user to group: %v", err)
	}

	// Create two model entries
	var model1ID, model2ID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "test.model.a", "Test Model A", "manual").Scan(&model1ID)
	if err != nil {
		t.Fatalf("Failed to create model1: %v", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "test.model.b", "Test Model B", "manual").Scan(&model2ID)
	if err != nil {
		t.Fatalf("Failed to create model2: %v", err)
	}

	// Create access right for model1 (full access)
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "model_a_access", model1ID, groupID, true, true, true, true, true)
	if err != nil {
		t.Fatalf("Failed to create access right for model1: %v", err)
	}

	// Create access right for model2 (read only)
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, "model_b_access", model2ID, groupID, true, false, false, false, true)
	if err != nil {
		t.Fatalf("Failed to create access right for model2: %v", err)
	}

	// Load access rights
	err = service.LoadAccessRights(ctx)
	if err != nil {
		t.Fatalf("Failed to load access rights: %v", err)
	}

	// Test model1 (should have all permissions)
	permissions := []Permission{PermRead, PermWrite, PermCreate, PermUnlink}
	for _, perm := range permissions {
		hasAccess, err := service.CheckAccess(ctx, "test.model.a", perm, userID)
		if err != nil {
			t.Fatalf("Failed to check %v access for model1: %v", perm, err)
		}
		if !hasAccess {
			t.Errorf("User should have %v access to model1", perm)
		}
	}

	// Test model2 (should have read only)
	hasRead, err := service.CheckAccess(ctx, "test.model.b", PermRead, userID)
	if err != nil {
		t.Fatalf("Failed to check read access for model2: %v", err)
	}
	if !hasRead {
		t.Error("User should have read access to model2")
	}

	hasWrite, err := service.CheckAccess(ctx, "test.model.b", PermWrite, userID)
	if err != nil {
		t.Fatalf("Failed to check write access for model2: %v", err)
	}
	if hasWrite {
		t.Error("User should not have write access to model2")
	}
}

