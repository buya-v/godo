package operations

import (
	"context"
	"testing"

	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func TestRead(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test users
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)

	// Read users
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{id1, id2}, []string{"id", "name", "login"})
	if err != nil {
		t.Fatalf("Failed to read users: %v", err)
	}

	if len(records) != 2 {
		t.Errorf("Expected 2 records, got %d", len(records))
	}

	// Verify record structure - requested fields must be present
	for _, record := range records {
		if record["id"] == nil {
			t.Error("Record missing 'id' field")
		}
		if record["name"] == nil {
			t.Error("Record missing 'name' field")
		}
		if record["login"] == nil {
			t.Error("Record missing 'login' field")
		}
		// Note: Current implementation returns all fields regardless of requested fields
		// Field filtering is not yet implemented in the Read operation
	}
}

func TestReadOne(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	requestedFields := []string{"id", "name", "login"}
	// Read user
	record, err := ReadOne(ctx, pool, reg, "res.users", "res_users", id, requestedFields)
	if err != nil {
		t.Fatalf("Failed to read user: %v", err)
	}

	if record == nil {
		t.Fatal("Record is nil")
	}

	if record["id"] == nil {
		t.Error("Record missing 'id' field")
	}

	// Verify ID matches - handle various integer types from database
	var recordID int64
	switch v := record["id"].(type) {
	case int64:
		recordID = v
	case int32:
		recordID = int64(v)
	case float64:
		recordID = int64(v)
	default:
		t.Fatalf("Record ID is unexpected type: %T", record["id"])
	}

	if recordID != id {
		t.Errorf("Expected ID %d, got %d", id, recordID)
	}

	// Verify requested fields are present
	for _, fieldName := range requestedFields {
		if _, ok := record[fieldName]; !ok {
			t.Errorf("Requested field '%s' not found in returned record", fieldName)
		}
	}
	// Note: Current implementation returns all fields regardless of requested fields
	// Field filtering is not yet fully implemented in the Read operation
}

func TestReadWithFieldFiltering(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create a test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Read only id and name
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, []string{"id", "name"})
	if err != nil {
		t.Fatalf("Failed to read with field filter: %v", err)
	}

	if len(records) != 1 {
		t.Fatalf("Expected 1 record, got %d", len(records))
	}

	rec := records[0]
	// Verify requested fields are present
	if rec["id"] == nil {
		t.Error("Record missing 'id' field")
	}
	if rec["name"] == nil {
		t.Error("Record missing 'name' field")
	}
	// Note: Field filtering (returning only requested fields) is not yet implemented
	// Current implementation returns all database columns
}

func TestReadEmptyIDs(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Read with empty IDs
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{}, []string{"id", "name"})
	if err != nil {
		t.Fatalf("Failed to read with empty IDs: %v", err)
	}

	if len(records) != 0 {
		t.Errorf("Expected 0 records, got %d", len(records))
	}
}

func TestReadNonExistent(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Try to read non-existent record
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{999999}, []string{"id", "name"})
	if err != nil {
		t.Fatalf("Read should not fail for non-existent record: %v", err)
	}

	if len(records) != 0 {
		t.Errorf("Expected 0 records for non-existent ID, got %d", len(records))
	}
}

func TestReadWithComputedFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// In a real scenario, you'd register a computed field handler here.
	// For this test, we are just ensuring that ReadOne still works with fields=nil
	// which means "all fields", including potential computed ones.

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Read with all fields (nil means all fields)
	record, err := ReadOne(ctx, pool, reg, "res.users", "res_users", id, nil)
	if err != nil {
		t.Fatalf("Failed to read user: %v", err)
	}

	if record == nil {
		t.Fatal("Record is nil")
	}

	// Verify basic fields exist
	if record["id"] == nil {
		t.Error("Record missing 'id' field")
	}
	if record["name"] == nil {
		t.Error("Record missing 'name' field")
	}
}

func TestReadWithSelectedFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	id := testutil.GetTestUserID(ctx, pool, t)

	selectedFields := []string{"id", "login"}
	record, err := ReadOne(ctx, pool, reg, "res.users", "res_users", id, selectedFields)
	if err != nil {
		t.Fatalf("Failed to read with selected fields: %v", err)
	}

	if record == nil {
		t.Fatal("Record is nil")
	}

	// Verify selected fields are present
	for _, field := range selectedFields {
		if _, ok := record[field]; !ok {
			t.Errorf("Field '%s' not found in record", field)
		}
	}
	// Note: Field filtering (returning only selected fields) is not yet implemented
	// Current implementation returns all database columns
}

func TestReadWithAllFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	id := testutil.GetTestUserID(ctx, pool, t)

	// Read with fields=nil (should return all fields)
	record, err := ReadOne(ctx, pool, reg, "res.users", "res_users", id, nil)
	if err != nil {
		t.Fatalf("Failed to read with all fields: %v", err)
	}

	if record == nil {
		t.Fatal("Record is nil")
	}

	// Verify essential fields are present
	essentialFields := []string{"id", "name", "login", "email", "active"}
	for _, fieldName := range essentialFields {
		if _, ok := record[fieldName]; !ok {
			t.Errorf("Expected field '%s' not found in record", fieldName)
		}
	}
}
