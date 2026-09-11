package operations

import (
	"context"
	"errors"
	"testing"

	"github.com/buya-v/godo/internal/testutil"
)

func TestUnlink(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Delete user
	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{id})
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Delete user using UnlinkOne
	err := UnlinkOne(ctx, pool, nil, nil, "res.users", "res_users", id)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create multiple test users
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)
	id3 := testutil.GetTestUserID(ctx, pool, t)

	// Delete multiple users
	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{id1, id2, id3})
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Unlink with empty IDs should not error
	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{})
	if err != nil {
		t.Fatalf("Unlink with empty IDs should not error: %v", err)
	}
}

func TestUnlinkNonExistent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// This test previously asserted that unlinking a non-existent record is a
	// silent no-op. That was the bug, not the contract: Odoo 18 raises
	// MissingError, and godo answered "Record deleted successfully" with HTTP
	// 200 for a record that never existed. Verified against the pinned
	// reference: res.partner.unlink([999999]) -> odoo.exceptions.MissingError.
	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{999999})
	if err == nil {
		t.Fatal("expected unlink of a non-existent record to fail, got nil")
	}

	var missing *MissingRecordsError
	if !errors.As(err, &missing) {
		t.Fatalf("expected *MissingRecordsError, got %T: %v", err, err)
	}
	if len(missing.IDs) != 1 || missing.IDs[0] != 999999 {
		t.Errorf("expected missing ids [999999], got %v", missing.IDs)
	}
}

func TestUnlinkWithCascade(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	err = Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{userID})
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

func TestCanUnlinkEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// CanUnlink with empty IDs should return true
	canUnlink, err := CanUnlink(ctx, pool, "res.users", "res_users", []int64{})
	if err != nil {
		t.Fatalf("CanUnlink with empty IDs should not error: %v", err)
	}
	if !canUnlink {
		t.Error("CanUnlink with empty IDs should return true")
	}
}

func TestCanUnlinkSimple(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Check if user can be deleted
	canUnlink, err := CanUnlink(ctx, pool, "res.users", "res_users", []int64{id})
	if err != nil {
		t.Fatalf("CanUnlink failed: %v", err)
	}
	if !canUnlink {
		t.Error("User without references should be unlinkable")
	}
}

func TestCheckForeignKeyConstraintsEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Check with empty IDs should return nil
	err := checkForeignKeyConstraints(ctx, pool, "res_users", []int64{})
	if err != nil {
		t.Fatalf("checkForeignKeyConstraints with empty IDs should not error: %v", err)
	}
}

func TestCheckForeignKeyConstraintsNonExistent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Check non-existent record should return nil (no constraints)
	err := checkForeignKeyConstraints(ctx, pool, "res_users", []int64{999999})
	if err != nil {
		t.Fatalf("checkForeignKeyConstraints for non-existent record should not error: %v", err)
	}
}

func TestCheckForeignKeyConstraintsExistingRecord(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Check existing record without FK references should be okay
	err := checkForeignKeyConstraints(ctx, pool, "res_users", []int64{id})
	if err != nil {
		t.Fatalf("checkForeignKeyConstraints for unreferenced record should not error: %v", err)
	}
}

func TestCanUnlinkMultiple(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create multiple test users
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)

	// Check if both users can be deleted
	canUnlink, err := CanUnlink(ctx, pool, "res.users", "res_users", []int64{id1, id2})
	if err != nil {
		t.Fatalf("CanUnlink failed: %v", err)
	}
	if !canUnlink {
		t.Error("Users without references should be unlinkable")
	}
}

func TestUnlinkPartialSuccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create two test users
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)

	// Delete both at once
	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{id1, id2})
	if err != nil {
		t.Fatalf("Unlink failed: %v", err)
	}

	// Verify both are deleted
	for _, id := range []int64{id1, id2} {
		var count int
		pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", id).Scan(&count)
		if count != 0 {
			t.Errorf("User %d should have been deleted", id)
		}
	}
}

func TestUnlinkBulkLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Try to delete more than the bulk limit (1000)
	ids := make([]int64, 1001)
	for i := range ids {
		ids[i] = int64(i + 1)
	}

	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", ids)
	if err == nil {
		t.Error("Expected error for exceeding bulk limit")
	}
}

func TestUnlinkMixedExistNonExist(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create one test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// A mixed batch is all-or-nothing. This test previously asserted the
	// opposite -- that the existing record is deleted and the missing one
	// ignored. Checked against the pinned reference: unlink([existing, 999999])
	// raises MissingError naming only 999999, and the existing record is still
	// there afterwards.
	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{id, 999999})

	var missing *MissingRecordsError
	if !errors.As(err, &missing) {
		t.Fatalf("expected *MissingRecordsError for a mixed batch, got %T: %v", err, err)
	}
	if len(missing.IDs) != 1 || missing.IDs[0] != 999999 {
		t.Errorf("expected only the missing id to be named, got %v", missing.IDs)
	}

	// The existing record must survive: the batch is rejected before the DELETE.
	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", id).Scan(&count); err != nil {
		t.Fatalf("failed to count the existing user: %v", err)
	}
	if count != 1 {
		t.Errorf("the rejected batch was partially applied: existing user count = %d, want 1", count)
	}
}

// Deleting the same record twice must succeed once and then report it gone.
func TestUnlinkTwiceReportsMissingOnSecondCall(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	id := testutil.GetTestUserID(ctx, pool, t)

	if err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{id}); err != nil {
		t.Fatalf("first unlink failed: %v", err)
	}

	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{id})
	var missing *MissingRecordsError
	if !errors.As(err, &missing) {
		t.Fatalf("expected the second unlink to report the record missing, got %T: %v", err, err)
	}
}

// ExistingIDs is Odoo's exists(): it filters ids down to the records that are
// still there, in the caller's order, and answers an empty (non-nil) list when
// none survive -- nil would serialize as null over JSON-RPC, not [].
func TestExistingIDsKeepsOrderAndDropsMissing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	first := testutil.GetTestUserID(ctx, pool, t)
	second := testutil.GetTestUserID(ctx, pool, t)
	const missing int64 = 2147483003

	got, err := ExistingIDs(ctx, pool, "res_users", []int64{second, missing, first})
	if err != nil {
		t.Fatalf("ExistingIDs failed: %v", err)
	}
	if len(got) != 2 || got[0] != second || got[1] != first {
		t.Errorf("got %v, want [%d %d] in the caller's order without the missing id", got, second, first)
	}

	for name, ids := range map[string][]int64{"all missing": {missing}, "empty": {}} {
		got, err := ExistingIDs(ctx, pool, "res_users", ids)
		if err != nil {
			t.Fatalf("%s: ExistingIDs failed: %v", name, err)
		}
		if got == nil || len(got) != 0 {
			t.Errorf("%s: got %#v, want an empty non-nil slice", name, got)
		}
	}
}
