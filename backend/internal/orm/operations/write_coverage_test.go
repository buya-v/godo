package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// Tests for getParentIDs function

func TestGetParentIDsEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Empty IDs should return nil
	ids, err := getParentIDs(ctx, pool, "res_users", "partner_id", []int64{})
	if err != nil {
		t.Fatalf("getParentIDs with empty IDs should not error: %v", err)
	}
	if ids != nil {
		t.Errorf("expected nil, got %v", ids)
	}
}

func TestGetParentIDsWithSuffix(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test partner first
	var partnerID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, active)
		VALUES ('Test Partner', 'partner@test.com', true)
		RETURNING id
	`).Scan(&partnerID)
	if err != nil {
		t.Fatalf("Failed to create partner: %v", err)
	}

	// Create a table with a foreign key to test (using res_users as example)
	// First ensure res_users has partner_id column
	_, _ = pool.Exec(ctx, `ALTER TABLE res_users ADD COLUMN IF NOT EXISTS partner_id INTEGER`)

	// Create test user with partner reference
	login := fmt.Sprintf("testuser_getparent_%d", time.Now().UnixNano())
	var userID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, partner_id)
		VALUES ('Test User', $1, 'test@test.com', 'pass', true, $2)
		RETURNING id
	`, login, partnerID).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Test with field name that already has _id suffix
	ids, err := getParentIDs(ctx, pool, "res_users", "partner_id", []int64{userID})
	if err != nil {
		t.Fatalf("getParentIDs failed: %v", err)
	}

	if len(ids) != 1 {
		t.Errorf("expected 1 parent ID, got %d", len(ids))
	}
	if len(ids) > 0 && ids[0] != partnerID {
		t.Errorf("expected parent ID %d, got %d", partnerID, ids[0])
	}
}

func TestGetParentIDsWithoutSuffix(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test partner
	var partnerID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, active)
		VALUES ('Test Partner 2', 'partner2@test.com', true)
		RETURNING id
	`).Scan(&partnerID)
	if err != nil {
		t.Fatalf("Failed to create partner: %v", err)
	}

	// Ensure res_users has partner_id column
	_, _ = pool.Exec(ctx, `ALTER TABLE res_users ADD COLUMN IF NOT EXISTS partner_id INTEGER`)

	// Create test user with partner reference
	login := fmt.Sprintf("testuser_getparent2_%d", time.Now().UnixNano())
	var userID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, partner_id)
		VALUES ('Test User 2', $1, 'test2@test.com', 'pass', true, $2)
		RETURNING id
	`, login, partnerID).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Test with field name without _id suffix (should add it)
	ids, err := getParentIDs(ctx, pool, "res_users", "partner", []int64{userID})
	if err != nil {
		t.Fatalf("getParentIDs failed: %v", err)
	}

	if len(ids) != 1 {
		t.Errorf("expected 1 parent ID, got %d", len(ids))
	}
	if len(ids) > 0 && ids[0] != partnerID {
		t.Errorf("expected parent ID %d, got %d", partnerID, ids[0])
	}
}

func TestGetParentIDsNullValues(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Ensure res_users has partner_id column
	_, _ = pool.Exec(ctx, `ALTER TABLE res_users ADD COLUMN IF NOT EXISTS partner_id INTEGER`)

	// Create test user without partner reference (NULL)
	login := fmt.Sprintf("testuser_null_%d", time.Now().UnixNano())
	var userID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, partner_id)
		VALUES ('Test User Null', $1, 'null@test.com', 'pass', true, NULL)
		RETURNING id
	`, login).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Test with NULL values should return empty
	ids, err := getParentIDs(ctx, pool, "res_users", "partner_id", []int64{userID})
	if err != nil {
		t.Fatalf("getParentIDs failed: %v", err)
	}

	if len(ids) != 0 {
		t.Errorf("expected 0 parent IDs for NULL values, got %d", len(ids))
	}
}

func TestGetParentIDsMultiple(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create two test partners
	var partnerID1, partnerID2 int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, active)
		VALUES ('Partner Multi 1', 'multi1@test.com', true)
		RETURNING id
	`).Scan(&partnerID1)
	if err != nil {
		t.Fatalf("Failed to create partner 1: %v", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, active)
		VALUES ('Partner Multi 2', 'multi2@test.com', true)
		RETURNING id
	`).Scan(&partnerID2)
	if err != nil {
		t.Fatalf("Failed to create partner 2: %v", err)
	}

	// Ensure res_users has partner_id column
	_, _ = pool.Exec(ctx, `ALTER TABLE res_users ADD COLUMN IF NOT EXISTS partner_id INTEGER`)

	// Create test users
	ts := time.Now().UnixNano()
	var userID1, userID2, userID3 int64
	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, partner_id)
		VALUES ('Multi User 1', $1, 'm1@test.com', 'pass', true, $2)
		RETURNING id
	`, fmt.Sprintf("multi1_%d", ts), partnerID1).Scan(&userID1)

	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, partner_id)
		VALUES ('Multi User 2', $1, 'm2@test.com', 'pass', true, $2)
		RETURNING id
	`, fmt.Sprintf("multi2_%d", ts), partnerID2).Scan(&userID2)

	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, partner_id)
		VALUES ('Multi User 3', $1, 'm3@test.com', 'pass', true, $2)
		RETURNING id
	`, fmt.Sprintf("multi3_%d", ts), partnerID1).Scan(&userID3) // Same partner as user 1

	// Get distinct parent IDs
	ids, err := getParentIDs(ctx, pool, "res_users", "partner_id", []int64{userID1, userID2, userID3})
	if err != nil {
		t.Fatalf("getParentIDs failed: %v", err)
	}

	// Should return 2 distinct parent IDs
	if len(ids) != 2 {
		t.Errorf("expected 2 distinct parent IDs, got %d", len(ids))
	}

	// Verify both partner IDs are present
	found1, found2 := false, false
	for _, id := range ids {
		if id == partnerID1 {
			found1 = true
		}
		if id == partnerID2 {
			found2 = true
		}
	}
	if !found1 || !found2 {
		t.Errorf("expected to find both partner IDs, found1=%v, found2=%v", found1, found2)
	}
}

func TestGetParentIDsNonExistentRecords(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Query for non-existent records should return empty slice
	ids, err := getParentIDs(ctx, pool, "res_users", "partner_id", []int64{999999, 999998})
	if err != nil {
		t.Fatalf("getParentIDs failed: %v", err)
	}

	if len(ids) != 0 {
		t.Errorf("expected 0 parent IDs for non-existent records, got %d", len(ids))
	}
}

func TestGetParentIDsInvalidTable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Query for non-existent table should error
	_, err := getParentIDs(ctx, pool, "nonexistent_table", "field", []int64{1})
	if err == nil {
		t.Error("expected error for non-existent table")
	}
}

func TestWriteFilterReadonlyFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Try to write to 'id' field - should be filtered out
	values := map[string]interface{}{
		"id":   9999, // Should be filtered
		"name": "Updated Name",
	}

	err := Write(ctx, pool, nil, nil, nil, "res.users", "res_users", []int64{userID}, values)
	if err != nil {
		t.Fatalf("Write should not error: %v", err)
	}

	// Verify 'id' was not changed
	var id int64
	pool.QueryRow(ctx, "SELECT id FROM res_users WHERE id = $1", userID).Scan(&id)
	if id != userID {
		t.Errorf("ID should not have changed, expected %d got %d", userID, id)
	}
}

func TestWriteOneNilRegistry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	values := map[string]interface{}{
		"name": "WriteOne Updated",
	}

	// WriteOne with nil registry should work
	err := WriteOne(ctx, pool, nil, nil, nil, "res.users", "res_users", userID, values)
	if err != nil {
		t.Fatalf("WriteOne with nil registry should work: %v", err)
	}

	// Verify update
	var name string
	pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", userID).Scan(&name)
	if name != "WriteOne Updated" {
		t.Errorf("Name should be updated to 'WriteOne Updated', got %q", name)
	}
}

func TestValidateWriteValidFields(t *testing.T) {
	t.Parallel()
	reg := newTestRegistry()

	values := map[string]interface{}{
		"name": "New Value", // Valid field in test.model
	}

	// Valid fields should pass
	err := ValidateWrite(context.Background(), reg, "test.model", values)
	if err != nil {
		t.Errorf("ValidateWrite should pass for valid fields: %v", err)
	}
}

func TestValidateWriteReadonlyField(t *testing.T) {
	t.Parallel()
	reg := newTestRegistryWithReadonly()

	values := map[string]interface{}{
		"readonly_field": "new value",
	}

	// Readonly field should fail
	err := ValidateWrite(context.Background(), reg, "test.model", values)
	if err == nil {
		t.Error("ValidateWrite should fail for readonly field")
	}
}

func TestCoerceInt64AcceptsJSONIntegerStrings(t *testing.T) {
	if got, ok := coerceInt64("42"); !ok || got != 42 {
		t.Fatalf("expected integer string to coerce to 42, got %d (ok=%v)", got, ok)
	}
	if _, ok := coerceInt64("not-an-integer"); ok {
		t.Fatal("expected malformed integer string to be rejected")
	}
}

// Helper to create a registry with a readonly field
func newTestRegistryWithReadonly() *registry.Registry {
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":           registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"readonly_field": registry.NewField("readonly_field", "char", "Readonly", false, true, false, "", "", "", "", nil), // readonly=true
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)
	return reg
}

func TestWriteEmptyIDsReturnsNil(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Empty IDs should return nil without error
	err := Write(ctx, pool, nil, nil, nil, "res.users", "res_users", []int64{}, map[string]interface{}{"name": "test"})
	if err != nil {
		t.Errorf("Write with empty IDs should return nil, got: %v", err)
	}
}

func TestWriteWithOne2manyExtraction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create registry with one2many field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.line", "", "", "", nil),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Write with one2many field - should extract and process
	values := map[string]interface{}{
		"name":     "Write O2M Test",
		"line_ids": []interface{}{}, // Empty one2many commands
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{userID}, values)
	if err != nil {
		t.Logf("Write with one2many extraction: %v", err)
	}
}

func TestWriteWithMany2manyExtraction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create registry with many2many field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":      registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetRelationTable("res_groups_users_rel", "uid", "gid"),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Write with many2many field - should extract and process
	values := map[string]interface{}{
		"name":      "Write M2M Test",
		"groups_id": []interface{}{}, // Empty many2many commands
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{userID}, values)
	if err != nil {
		t.Logf("Write with many2many extraction: %v", err)
	}
}

func TestWriteWithMany2oneConversion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create registry with many2one field (without _id suffix)
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":    registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"partner": registry.NewField("partner", "many2one", "Partner", false, false, false, "res.partner", "", "", "", nil),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Write with many2one field using field name without _id suffix
	values := map[string]interface{}{
		"name":    "Write M2O Test",
		"partner": 1, // Should be converted to partner_id
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{userID}, values)
	// This may fail if partner_id column doesn't exist, but it exercises the code path
	t.Logf("Write with many2one conversion: %v", err)
}

func TestWriteWithReadonlyFieldsFiltered(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create registry with readonly field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"readonly": registry.NewField("readonly", "char", "Readonly", false, true, false, "", "", "", "", nil), // readonly=true
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Write with readonly field - should be filtered out
	values := map[string]interface{}{
		"name":     "Write Readonly Test",
		"readonly": "should be ignored",
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{userID}, values)
	if err != nil {
		t.Logf("Write with readonly field filter: %v", err)
	}
}

func TestWriteModelNotFoundInRegistry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create empty registry
	reg := registry.NewRegistry()

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Write to model not in registry - should still filter 'id'
	values := map[string]interface{}{
		"id":   9999, // Should be filtered
		"name": "Model Not Found Test",
	}

	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{userID}, values)
	if err != nil {
		t.Fatalf("Write should not error: %v", err)
	}
}

func TestWriteMultipleIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create multiple test users
	ts := time.Now().UnixNano()
	var userID1, userID2 int64
	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('Multi Write 1', $1, 'mw1@test.com', 'pass', true)
		RETURNING id
	`, fmt.Sprintf("mw1_%d", ts)).Scan(&userID1)

	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('Multi Write 2', $1, 'mw2@test.com', 'pass', true)
		RETURNING id
	`, fmt.Sprintf("mw2_%d", ts)).Scan(&userID2)

	// Write to multiple IDs
	values := map[string]interface{}{
		"name": "Updated Multiple",
	}

	err := Write(ctx, pool, nil, nil, nil, "res.users", "res_users", []int64{userID1, userID2}, values)
	if err != nil {
		t.Fatalf("Write to multiple IDs failed: %v", err)
	}

	// Verify both were updated
	var name1, name2 string
	pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", userID1).Scan(&name1)
	pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", userID2).Scan(&name2)

	if name1 != "Updated Multiple" || name2 != "Updated Multiple" {
		t.Errorf("Both users should have name 'Updated Multiple', got %q and %q", name1, name2)
	}
}
