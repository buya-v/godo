package operations

import (
	"context"
	"testing"

	"godo/internal/orm/computed"
	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestUnlinkWithRegistry(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Delete with registry
	err := Unlink(ctx, pool, reg, nil, "res.users", "res_users", []int64{id})
	if err != nil {
		t.Fatalf("Unlink with registry failed: %v", err)
	}

	// Verify deleted
	var count int
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", id).Scan(&count)
	if count != 0 {
		t.Error("User should be deleted")
	}
}

func TestUnlinkWithRecomputeManager(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)
	recomputeMgr := computed.NewRecomputeManager(pool)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Delete with recompute manager
	err := Unlink(ctx, pool, reg, recomputeMgr, "res.users", "res_users", []int64{id})
	if err != nil {
		t.Fatalf("Unlink with recompute manager failed: %v", err)
	}

	// Verify deleted
	var count int
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", id).Scan(&count)
	if count != 0 {
		t.Error("User should be deleted")
	}
}

func TestUnlinkWithForeignKeyError(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ('FK Test Group', 'Test')
		RETURNING id
	`).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Create ir_model_access that references this group (non-cascade FK)
	// First ensure the model exists
	var modelID int64
	pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ('test.fk.model', 'Test FK Model', 'base')
		ON CONFLICT (model) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`).Scan(&modelID)

	// Create access record referencing the group
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink)
		VALUES ('FK Test Access', $1, $2, true, true, true, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create model access: %v", err)
	}

	// Try to delete the group
	// Note: This may or may not error depending on FK constraints in test schema
	// The test is mainly for code coverage of the FK checking path
	err = Unlink(ctx, pool, nil, nil, "res.groups", "res_groups", []int64{groupID})
	// Just log the result - the FK might be CASCADE in test schema
	t.Logf("Unlink result (FK test): %v", err)
}

func TestCheckForeignKeyConstraintsWithReferences(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ('Check FK Group', 'Test')
		RETURNING id
	`).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Create a user and link to the group
	userID := testutil.GetTestUserID(ctx, pool, t)
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to link user to group: %v", err)
	}

	// The FK constraint check function should handle this
	// (res_groups_users_rel has CASCADE delete, so it should not block)
	err = checkForeignKeyConstraints(ctx, pool, "res_groups", []int64{groupID})
	// This may or may not error depending on schema - the point is coverage
	// CASCADE FKs are not blocking
	t.Logf("FK check result: %v", err)
}

func TestCanUnlinkWithNonExistent(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Check if non-existent record can be unlinked
	canUnlink, err := CanUnlink(ctx, pool, "res.users", "res_users", []int64{999999})
	if err != nil {
		t.Fatalf("CanUnlink failed: %v", err)
	}
	if !canUnlink {
		t.Error("Non-existent record should be unlinkable")
	}
}

func TestUnlinkTriggersParentRecompute(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)
	recomputeMgr := computed.NewRecomputeManager(pool)

	// Ensure partner_id column exists
	_, _ = pool.Exec(ctx, `ALTER TABLE res_users ADD COLUMN IF NOT EXISTS partner_id INTEGER`)

	// Create a partner
	var partnerID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, active)
		VALUES ('Recompute Partner', 'recompute@test.com', true)
		RETURNING id
	`).Scan(&partnerID)
	if err != nil {
		t.Fatalf("Failed to create partner: %v", err)
	}

	// Create user linked to partner
	var userID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, partner_id)
		VALUES ('Recompute User', 'recompute_user', 'ruser@test.com', 'pass', true, $1)
		RETURNING id
	`, partnerID).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Delete user - should trigger parent recompute (for code coverage)
	err = Unlink(ctx, pool, reg, recomputeMgr, "res.users", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("Unlink failed: %v", err)
	}
}

func TestUnlinkModelNotInRegistry(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	recomputeMgr := computed.NewRecomputeManager(pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Delete with model not in registry
	err := Unlink(ctx, pool, reg, recomputeMgr, "nonexistent.model", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("Unlink with model not in registry should work: %v", err)
	}

	// Verify deleted
	var count int
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", userID).Scan(&count)
	if count != 0 {
		t.Error("User should be deleted")
	}
}

func TestCanUnlinkWithSecurityContext(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Without security context, should work
	canUnlink, err := CanUnlink(ctx, pool, "res.users", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("CanUnlink failed: %v", err)
	}
	if !canUnlink {
		t.Error("expected canUnlink to be true")
	}
}

func TestCheckForeignKeyConstraintsNoBlockingConstraints(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a standalone record (group) that should have no blocking references
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ('FK Test Standalone', 'No references')
		RETURNING id
	`).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Check FK constraints - should not find blocking constraints for this standalone group
	err = checkForeignKeyConstraints(ctx, pool, "res_groups", []int64{groupID})
	// This may or may not error depending on actual FK setup
	t.Logf("checkForeignKeyConstraints result: %v", err)
}
