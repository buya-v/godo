package models

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/testutil"
)

func TestCreateTestUser(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	ctx := context.Background()

	// First call - should create user
	err := CreateTestUser(ctx, pool)
	if err != nil {
		t.Fatalf("CreateTestUser failed: %v", err)
	}

	// Verify user exists
	var login string
	err = pool.QueryRow(ctx, `SELECT login FROM res_users WHERE login = 'test'`).Scan(&login)
	if err != nil {
		t.Fatalf("test user not found: %v", err)
	}
	if login != "test" {
		t.Errorf("expected login 'test', got %s", login)
	}

	// Second call - should update (not error)
	err = CreateTestUser(ctx, pool)
	if err != nil {
		t.Fatalf("CreateTestUser (second call) failed: %v", err)
	}
}

func TestCreateTestGroup(t *testing.T) {
	pool := testutil.SharedTestDB(t)

	ctx := context.Background()

	// Clean up any existing test groups first
	_, _ = pool.Exec(ctx, `DELETE FROM res_groups WHERE name IN ('Test Group', 'Test User Group')`)

	// First call - should create group
	groupID1, err := CreateTestGroup(ctx, pool)
	if err != nil {
		t.Fatalf("CreateTestGroup failed: %v", err)
	}
	if groupID1 == 0 {
		t.Error("expected non-zero group ID")
	}

	// Second call - should return existing group
	groupID2, err := CreateTestGroup(ctx, pool)
	if err != nil {
		t.Fatalf("CreateTestGroup (second call) failed: %v", err)
	}
	if groupID2 != groupID1 {
		t.Errorf("expected same group ID %d, got %d", groupID1, groupID2)
	}
}

func TestAssignUserToGroup(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	// Use a unique user to avoid interference from parallel tests that
	// delete/recreate the shared "test" user via SetupTestSecurity
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create a unique group for this test
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment, create_date, write_date)
		VALUES ('assign_test_group', 'test', NOW(), NOW())
		ON CONFLICT DO NOTHING
		RETURNING id
	`).Scan(&groupID)
	if err != nil {
		// Group might already exist from a previous run
		err = pool.QueryRow(ctx, `SELECT id FROM res_groups WHERE name = 'assign_test_group'`).Scan(&groupID)
		if err != nil {
			t.Fatalf("failed to get/create test group: %v", err)
		}
	}

	// Assign user to group
	err = AssignUserToGroup(ctx, pool, userID, groupID)
	if err != nil {
		t.Fatalf("AssignUserToGroup failed: %v", err)
	}

	// Verify assignment
	var exists bool
	err = pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM res_groups_users_rel WHERE uid = $1 AND gid = $2)
	`, userID, groupID).Scan(&exists)
	if err != nil {
		t.Fatalf("failed to check assignment: %v", err)
	}
	if !exists {
		t.Error("user-group assignment not found")
	}

	// Second call - should not error (idempotent)
	err = AssignUserToGroup(ctx, pool, userID, groupID)
	if err != nil {
		t.Fatalf("AssignUserToGroup (second call) failed: %v", err)
	}
}

func TestCreateLimitedAccessRights(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	ctx := context.Background()

	// Create test group
	groupID, err := CreateTestGroup(ctx, pool)
	if err != nil {
		t.Fatalf("CreateTestGroup failed: %v", err)
	}

	// Create limited access rights
	err = CreateLimitedAccessRights(ctx, pool, groupID)
	if err != nil {
		t.Fatalf("CreateLimitedAccessRights failed: %v", err)
	}

	// Verify access rights were created for res.partner (if model exists)
	var modelID int64
	err = pool.QueryRow(ctx, `SELECT id FROM ir_model WHERE model = 'res.partner'`).Scan(&modelID)
	if err == nil {
		// Model exists, check access rights
		var permRead, permWrite, permCreate, permUnlink bool
		err = pool.QueryRow(ctx, `
			SELECT perm_read, perm_write, perm_create, perm_unlink
			FROM ir_model_access
			WHERE model_id = $1 AND group_id = $2
		`, modelID, groupID).Scan(&permRead, &permWrite, &permCreate, &permUnlink)
		if err == nil {
			// res.partner should be read-only
			if !permRead {
				t.Error("expected perm_read for res.partner")
			}
			if permWrite {
				t.Error("expected no perm_write for res.partner")
			}
			if permCreate {
				t.Error("expected no perm_create for res.partner")
			}
			if permUnlink {
				t.Error("expected no perm_unlink for res.partner")
			}
		}
	}

	// Second call - should update (not error)
	err = CreateLimitedAccessRights(ctx, pool, groupID)
	if err != nil {
		t.Fatalf("CreateLimitedAccessRights (second call) failed: %v", err)
	}
}

func TestSetupTestSecurity(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	ctx := context.Background()

	// Ensure admin user exists for the test
	var adminExists bool
	err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM res_users WHERE login = 'admin')`).Scan(&adminExists)
	if err != nil {
		t.Fatalf("failed to check admin user: %v", err)
	}
	if !adminExists {
		// Create admin user if it doesn't exist
		_, err = pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, password, active, create_date, write_date)
			VALUES ('Admin', 'admin', 'admin@example.com', 'hashed', true, NOW(), NOW())
		`)
		if err != nil {
			t.Fatalf("failed to create admin user: %v", err)
		}
	}

	// Run setup
	err = SetupTestSecurity(ctx, pool)
	if err != nil {
		t.Fatalf("SetupTestSecurity failed: %v", err)
	}

	// Verify test user exists
	var testLogin string
	err = pool.QueryRow(ctx, `SELECT login FROM res_users WHERE login = 'test'`).Scan(&testLogin)
	if err != nil {
		t.Fatalf("test user not found: %v", err)
	}

	// Verify test group exists
	var groupName string
	err = pool.QueryRow(ctx, `SELECT name FROM res_groups WHERE name IN ('Test Group', 'Test User Group')`).Scan(&groupName)
	if err != nil {
		t.Fatalf("test group not found: %v", err)
	}

	// Verify user is in group
	var isInGroup bool
	err = pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM res_groups_users_rel r
			JOIN res_users u ON r.uid = u.id
			JOIN res_groups g ON r.gid = g.id
			WHERE u.login = 'test' AND g.name IN ('Test Group', 'Test User Group')
		)
	`).Scan(&isInGroup)
	if err != nil {
		t.Fatalf("failed to check group membership: %v", err)
	}
	if !isInGroup {
		t.Error("test user not in test group")
	}
}

func TestSetupTestSecurity_NoAdmin(t *testing.T) {
	pool := testutil.SharedTestDB(t)

	ctx := context.Background()

	// Delete admin user if exists
	_, _ = pool.Exec(ctx, `DELETE FROM res_users WHERE login = 'admin'`)

	// Ensure admin is restored when this test completes
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, password, active)
			VALUES ('Administrator', 'admin', 'admin@example.com', 'admin', true)
			ON CONFLICT (login) DO NOTHING
		`)
	})

	// Should fail without admin user
	err := SetupTestSecurity(ctx, pool)
	if err == nil {
		t.Error("expected error when admin user not found")
	}
}
