package operations

import (
	"context"
	"testing"

	"github.com/odoo-core/platform/internal/testutil"
)

func TestUnlink(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Delete user
	err := Unlink(ctx, pool, "res.users", "res_users", []int64{id})
	if err != nil {
		t.Fatalf("Failed to unlink: %v", err)
	}

	// Verify user was deleted
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", id).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check if user exists: %v", err)
	}

	if count != 0 {
		t.Error("User should have been deleted")
	}
}

func TestUnlinkOne(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Delete user using UnlinkOne
	err := UnlinkOne(ctx, pool, "res.users", "res_users", id)
	if err != nil {
		t.Fatalf("Failed to unlink one: %v", err)
	}

	// Verify user was deleted
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", id).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check if user exists: %v", err)
	}

	if count != 0 {
		t.Error("User should have been deleted")
	}
}

func TestUnlinkMultiple(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create multiple test users
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)
	id3 := testutil.GetTestUserID(ctx, pool, t)

	// Delete multiple users
	err := Unlink(ctx, pool, "res.users", "res_users", []int64{id1, id2, id3})
	if err != nil {
		t.Fatalf("Failed to unlink multiple: %v", err)
	}

	// Verify all users were deleted
	for _, id := range []int64{id1, id2, id3} {
		var count int
		err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", id).Scan(&count)
		if err != nil {
			t.Fatalf("Failed to check if user exists: %v", err)
		}

		if count != 0 {
			t.Errorf("User %d should have been deleted", id)
		}
	}
}

func TestUnlinkEmptyIDs(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Unlink with empty IDs should not error
	err := Unlink(ctx, pool, "res.users", "res_users", []int64{})
	if err != nil {
		t.Fatalf("Unlink with empty IDs should not error: %v", err)
	}
}

func TestUnlinkNonExistent(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Try to delete non-existent record (should not error, just do nothing)
	err := Unlink(ctx, pool, "res.users", "res_users", []int64{999999})
	if err != nil {
		t.Fatalf("Unlink of non-existent record should not error: %v", err)
	}
}

func TestUnlinkWithCascade(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create a group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Group", "Test").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Link user to group
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to link user to group: %v", err)
	}

	// Delete user (should cascade delete the relationship)
	err = Unlink(ctx, pool, "res.users", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("Failed to unlink user: %v", err)
	}

	// Verify relationship was cascade deleted
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_groups_users_rel WHERE uid = $1", userID).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check relationship: %v", err)
	}

	if count != 0 {
		t.Error("Relationship should have been cascade deleted")
	}
}

