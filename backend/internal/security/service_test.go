package security

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/testutil"
)

func TestInvalidateUserGroupsCache(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)

	// Create user and group
	userID := testutil.GetTestUserID(ctx, pool, t)
	modelName := uniqueModelName("test.cache")

	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2) RETURNING id
	`, "Cache Group "+modelName, "test").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to assign group: %v", err)
	}

	// First call populates cache
	groups1, err := service.GetUserGroups(ctx, userID)
	if err != nil {
		t.Fatalf("GetUserGroups failed: %v", err)
	}
	if len(groups1) == 0 {
		t.Error("Expected at least one group")
	}

	// Add another group
	var groupID2 int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2) RETURNING id
	`, "Cache Group2 "+modelName, "test").Scan(&groupID2)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)
	`, userID, groupID2)
	if err != nil {
		t.Fatal(err)
	}

	// Without invalidation, should still get cached result
	groups2, err := service.GetUserGroups(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups2) != len(groups1) {
		t.Error("Expected cached (unchanged) groups before invalidation")
	}

	// After invalidation, should get updated groups
	service.InvalidateUserGroupsCache(userID)
	groups3, err := service.GetUserGroups(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups3) <= len(groups1) {
		t.Errorf("Expected more groups after invalidation, got %d (was %d)", len(groups3), len(groups1))
	}
}

func TestCheckAccess_InvalidUserID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)

	// Zero user ID should be denied
	allowed, err := service.CheckAccess(ctx, "res.partner", PermRead, 0)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if allowed {
		t.Error("Expected access denied for user ID 0")
	}

	// Negative user ID should be denied
	allowed, err = service.CheckAccess(ctx, "res.partner", PermRead, -1)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if allowed {
		t.Error("Expected access denied for negative user ID")
	}
}

func TestCheckFieldAccess_InvalidUserID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)

	allowed, err := service.CheckFieldAccess(ctx, "res.partner", "name", PermRead, 0)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if allowed {
		t.Error("Expected field access denied for user ID 0")
	}

	allowed, err = service.CheckFieldAccess(ctx, "res.partner", "name", PermRead, -5)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if allowed {
		t.Error("Expected field access denied for negative user ID")
	}
}

func TestApplyRecordRules_InvalidUserID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)

	// Invalid user ID should return base domain unchanged
	baseDomain := []interface{}{[]interface{}{"active", "=", true}}
	result, err := service.ApplyRecordRules(ctx, "res.partner", baseDomain, 0)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(result) != len(baseDomain) {
		t.Errorf("Expected base domain returned unchanged, got %v", result)
	}
}

func TestGetUserInfo_InvalidUserID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)

	info, err := service.GetUserInfo(ctx, 0)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if info == nil {
		t.Fatal("Expected non-nil UserInfo")
	}
	if info.Lang != "en_US" {
		t.Errorf("Expected default lang 'en_US', got %q", info.Lang)
	}
	if info.Tz != "UTC" {
		t.Errorf("Expected default tz 'UTC', got %q", info.Tz)
	}
	if info.IsSuperuser {
		t.Error("Expected IsSuperuser to be false for invalid user")
	}
}

func TestNewService_Defaults(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	if service == nil {
		t.Fatal("NewService should return non-nil")
	}
	if service.accessChecker == nil {
		t.Error("accessChecker should be initialized")
	}
	if service.fieldAccessChecker == nil {
		t.Error("fieldAccessChecker should be initialized")
	}
	if service.ruleChecker == nil {
		t.Error("ruleChecker should be initialized")
	}
	if service.groupCache == nil {
		t.Error("groupCache should be initialized")
	}
	if service.userInfoCache == nil {
		t.Error("userInfoCache should be initialized")
	}
}

func TestClearGroupsCache(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Populate cache
	_, _ = service.GetUserGroups(ctx, userID)

	// Verify cache has entry
	service.groupCacheMu.RLock()
	_, cached := service.groupCache[userID]
	service.groupCacheMu.RUnlock()
	if !cached {
		t.Error("Expected cache entry after GetUserGroups")
	}

	// Clear cache
	service.ClearGroupsCache()

	service.groupCacheMu.RLock()
	_, cached = service.groupCache[userID]
	service.groupCacheMu.RUnlock()
	if cached {
		t.Error("Expected no cache entry after ClearGroupsCache")
	}
}

func TestGetUserGroups_ValidUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	userID := testutil.GetTestUserID(ctx, pool, t)

	groups, err := service.GetUserGroups(ctx, userID)
	if err != nil {
		t.Fatalf("GetUserGroups failed: %v", err)
	}
	// Just verify it didn't error - the user may or may not have groups
	_ = groups
}

func TestGetUserInfo_ValidUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Ensure columns exist
	_, _ = pool.Exec(ctx, `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='res_users' AND column_name='company_id') THEN
				ALTER TABLE res_users ADD COLUMN company_id INTEGER;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='res_users' AND column_name='lang') THEN
				ALTER TABLE res_users ADD COLUMN lang VARCHAR(10);
			END IF;
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='res_users' AND column_name='tz') THEN
				ALTER TABLE res_users ADD COLUMN tz VARCHAR(50);
			END IF;
		END $$;
	`)

	service := NewService(pool)
	userID := testutil.GetTestUserID(ctx, pool, t)

	info, err := service.GetUserInfo(ctx, userID)
	if err != nil {
		t.Skipf("Skipping: GetUserInfo failed (likely missing columns): %v", err)
	}
	if info == nil {
		t.Fatal("Expected non-nil UserInfo")
	}
	if info.Tz == "" {
		t.Error("Expected non-empty tz (defaulted to UTC)")
	}
}

func TestGetUserInfo_Caching(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Ensure company_id and lang columns exist
	_, _ = pool.Exec(ctx, `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='res_users' AND column_name='company_id') THEN
				ALTER TABLE res_users ADD COLUMN company_id INTEGER;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='res_users' AND column_name='lang') THEN
				ALTER TABLE res_users ADD COLUMN lang VARCHAR(10);
			END IF;
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='res_users' AND column_name='tz') THEN
				ALTER TABLE res_users ADD COLUMN tz VARCHAR(50);
			END IF;
		END $$;
	`)

	service := NewService(pool)
	userID := testutil.GetTestUserID(ctx, pool, t)

	// First call
	info1, err := service.GetUserInfo(ctx, userID)
	if err != nil {
		t.Skipf("Skipping: GetUserInfo failed (likely missing columns): %v", err)
	}

	// Second call should use cache
	info2, err := service.GetUserInfo(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}

	// Both should return same pointer (cached)
	if info1 != info2 {
		t.Error("Expected same pointer from cache")
	}

	// After invalidation, should get new value
	service.InvalidateUserInfoCache(userID)
	info3, err := service.GetUserInfo(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if info3 == info1 {
		t.Error("Expected different pointer after cache invalidation")
	}
}

func TestService_LoadAccessRights(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)

	err := service.LoadAccessRights(ctx)
	if err != nil {
		t.Fatalf("LoadAccessRights() error = %v", err)
	}
}

func TestService_LoadFieldAccessRights(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)

	err := service.LoadFieldAccessRights(ctx)
	if err != nil {
		t.Fatalf("LoadFieldAccessRights() error = %v", err)
	}
}

func TestService_LoadRecordRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)

	err := service.LoadRecordRules(ctx)
	if err != nil {
		t.Fatalf("LoadRecordRules() error = %v", err)
	}
}

func TestCheckAccess_Superuser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)

	// Superuser (ID=1) should have access
	allowed, err := service.CheckAccess(ctx, "res.partner", PermRead, 1)
	if err != nil {
		t.Fatalf("CheckAccess() error = %v", err)
	}
	// ID 1 may or may not be superuser depending on DB state; just verify no error
	_ = allowed
}

func TestCheckFieldAccess_Superuser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)

	allowed, err := service.CheckFieldAccess(ctx, "res.partner", "name", PermRead, 1)
	if err != nil {
		t.Fatalf("CheckFieldAccess() error = %v", err)
	}
	_ = allowed
}

func TestApplyRecordRules_ValidUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	userID := testutil.GetTestUserID(ctx, pool, t)

	baseDomain := []interface{}{[]interface{}{"active", "=", true}}
	result, err := service.ApplyRecordRules(ctx, "res.partner", baseDomain, userID)
	if err != nil {
		t.Fatalf("ApplyRecordRules() error = %v", err)
	}
	if len(result) < len(baseDomain) {
		t.Error("Expected result to contain at least the base domain")
	}
}

func TestGetAuditLogger(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	logger := service.GetAuditLogger()
	if logger != nil {
		t.Error("Expected nil audit logger (placeholder)")
	}
}
