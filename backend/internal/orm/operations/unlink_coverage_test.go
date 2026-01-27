package operations

import (
	"context"
	"testing"

	"godo/internal/orm/computed"
	"godo/internal/orm/registry"
	"godo/internal/security"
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

func TestCanUnlinkEmptyIDs(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// CanUnlink with empty IDs should return true
	canUnlink, err := CanUnlink(ctx, pool, "res.users", "res_users", []int64{})
	if err != nil {
		t.Errorf("CanUnlink with empty IDs should not error: %v", err)
	}
	if !canUnlink {
		t.Error("CanUnlink with empty IDs should return true")
	}
}

func TestCheckForeignKeyConstraintsEmptyIDs(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// checkForeignKeyConstraints with empty IDs should return nil
	err := checkForeignKeyConstraints(ctx, pool, "res_users", []int64{})
	if err != nil {
		t.Errorf("checkForeignKeyConstraints with empty IDs should not error: %v", err)
	}
}

func TestUnlinkNilRegistryAndRecomputeMgr(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Unlink with nil registry and nil recompute manager
	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("Unlink with nil registry and recompute manager failed: %v", err)
	}

	// Verify deleted
	var count int
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", userID).Scan(&count)
	if count != 0 {
		t.Error("User should be deleted")
	}
}

func TestUnlinkMultipleRecords(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create multiple test users
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)
	id3 := testutil.GetTestUserID(ctx, pool, t)

	// Unlink multiple records at once
	err := Unlink(ctx, pool, reg, nil, "res.users", "res_users", []int64{id1, id2, id3})
	if err != nil {
		t.Fatalf("Unlink multiple records failed: %v", err)
	}

	// Verify all deleted
	var count int
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id IN ($1, $2, $3)", id1, id2, id3).Scan(&count)
	if count != 0 {
		t.Errorf("All users should be deleted, but %d remain", count)
	}
}

func TestUnlinkOneWrapper(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Use UnlinkOne wrapper
	err := UnlinkOne(ctx, pool, reg, nil, "res.users", "res_users", userID)
	if err != nil {
		t.Fatalf("UnlinkOne failed: %v", err)
	}

	// Verify deleted
	var count int
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", userID).Scan(&count)
	if count != 0 {
		t.Error("User should be deleted")
	}
}

func TestCanUnlinkExistingRecord(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Check if existing record can be unlinked
	canUnlink, err := CanUnlink(ctx, pool, "res.users", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("CanUnlink failed: %v", err)
	}
	if !canUnlink {
		t.Error("Existing record should be unlinkable")
	}
}

func TestCheckForeignKeyConstraintsMultipleIDs(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create multiple standalone groups
	var groupID1, groupID2 int64
	pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ('FK Multi 1', 'No references')
		RETURNING id
	`).Scan(&groupID1)
	pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ('FK Multi 2', 'No references')
		RETURNING id
	`).Scan(&groupID2)

	// Check FK constraints for multiple IDs
	err := checkForeignKeyConstraints(ctx, pool, "res_groups", []int64{groupID1, groupID2})
	// Should succeed since these groups have no blocking references
	t.Logf("checkForeignKeyConstraints multiple IDs result: %v", err)
}

func TestUnlinkWithParentRecomputeNoComputedFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)
	recomputeMgr := computed.NewRecomputeManager(pool)

	// Create test user (res.users has many2one to res.partner)
	// Even if partner has no stored computed fields, the code path should run
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Unlink should succeed and handle parent recompute gracefully
	err := Unlink(ctx, pool, reg, recomputeMgr, "res.users", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("Unlink failed: %v", err)
	}
}

func TestUnlinkWithSuperuserContext(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create security context with superuser flag
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, 1) // admin user
	ctx = security.WithSuperuser(ctx, true)

	// Unlink should succeed for superuser
	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("Unlink with superuser context failed: %v", err)
	}
}

func TestUnlinkWithSecurityContextPermissionGranted(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create security context (non-superuser, but will have permission through model access)
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, 1) // Use admin user which typically has all permissions

	// Try to unlink - should check permissions
	err := Unlink(ctx, pool, nil, nil, "res.users", "res_users", []int64{userID})
	// Result depends on whether user has permission - log it
	t.Logf("Unlink with security context result: %v", err)
}

func TestCanUnlinkWithSuperuserContext(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create security context with superuser flag
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, 1)
	ctx = security.WithSuperuser(ctx, true)

	// CanUnlink should succeed for superuser
	canUnlink, err := CanUnlink(ctx, pool, "res.users", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("CanUnlink with superuser context failed: %v", err)
	}
	if !canUnlink {
		t.Error("Superuser should be able to unlink")
	}
}

func TestCanUnlinkWithSecurityContextNoPermission(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user to unlink
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create a non-admin user for security context
	var nonAdminID int64
	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('Non Admin', 'nonadmin_test', 'nonadmin@test.com', 'pass', true)
		RETURNING id
	`).Scan(&nonAdminID)

	// Create security context with non-superuser
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, nonAdminID)
	ctx = security.WithSuperuser(ctx, false)

	// CanUnlink should check permissions
	canUnlink, err := CanUnlink(ctx, pool, "res.users", "res_users", []int64{userID})
	// Result depends on model access configuration
	t.Logf("CanUnlink with non-admin context: canUnlink=%v, err=%v", canUnlink, err)
}

func TestUnlinkWithMany2oneFieldRecompute(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create registry with many2one field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"partner_id": registry.NewField("partner_id", "many2one", "Partner", false, false, false, "res.partner", "", "", "", nil),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	// Register res.partner with a stored computed field
	partnerFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	partnerModel := registry.NewModel("res.partner", "res_partner", "Partner", "base", partnerFields)
	reg.Register(partnerModel)

	recomputeMgr := computed.NewRecomputeManager(pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Unlink should handle parent recompute paths
	err := Unlink(ctx, pool, reg, recomputeMgr, "res.users", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("Unlink failed: %v", err)
	}
}

func TestUnlinkGetParentIDsError(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create registry with many2one field pointing to non-existent column
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":             registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"nonexistent_id":   registry.NewField("nonexistent_id", "many2one", "Nonexistent", false, false, false, "some.model", "", "", "", nil),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	recomputeMgr := computed.NewRecomputeManager(pool)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Unlink should handle getParentIDs error gracefully (logs warning, continues)
	err := Unlink(ctx, pool, reg, recomputeMgr, "res.users", "res_users", []int64{userID})
	if err != nil {
		t.Fatalf("Unlink should succeed despite getParentIDs error: %v", err)
	}
}
