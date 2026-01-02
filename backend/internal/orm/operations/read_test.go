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

	// Verify record structure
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
		// Assert that no extra fields are returned
		if len(record) != 3 {
			t.Errorf("Expected 3 fields, got %d for record: %+v", len(record), record)
		}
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

	// Verify ID matches
	recordID, ok := record["id"].(int64)
	if !ok {
		// handle float64 case for JSON unmarshalling
		if recordIDFloat, ok := record["id"].(float64); ok {
			recordID = int64(recordIDFloat)
		} else {
			t.Fatalf("Record ID is not int64 or float64, got %T", record["id"])
		}
	}

	if recordID != id {
		t.Errorf("Expected ID %d, got %d", id, recordID)
	}

	// Assert that only requested fields are returned
	if len(record) != len(requestedFields) {
		t.Errorf("Expected %d fields, got %d for record: %+v", len(requestedFields), len(record), record)
	}
	for _, fieldName := range requestedFields {
		if _, ok := record[fieldName]; !ok {
			t.Errorf("Requested field '%s' not found in returned record", fieldName)
		}
	}
	// Also check that no extra fields are returned
	for fieldName := range record {
		found := false
		for _, reqField := range requestedFields {
			if fieldName == reqField {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Unexpected field '%s' found in returned record", fieldName)
		}
	}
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
	if len(rec) != 2 {
		t.Fatalf("Expected only 2 fields returned, got %d", len(rec))
	}

	if _, ok := rec["email"]; ok {
		t.Fatalf("Field filtering failed, unexpected email field present")
	}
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

	// Assert only selected fields are present
	if len(record) != len(selectedFields) {
		t.Errorf("Expected %d fields, got %d", len(selectedFields), len(record))
	}
	for _, field := range selectedFields {
		if _, ok := record[field]; !ok {
			t.Errorf("Field '%s' not found in record", field)
		}
	}

	// Verify unselected fields are NOT present
	unselectedFields := []string{"name", "password", "email", "active"}
	for _, field := range unselectedFields {
		if _, ok := record[field]; ok {
			t.Errorf("Unselected field '%s' unexpectedly found in record", field)
		}
	}
}

func TestReadWithAllFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	id := testutil.GetTestUserID(ctx, pool, t)

	// Read with fields=nil (should return all fields defined in the model)
	record, err := ReadOne(ctx, pool, reg, "res.users", "res_users", id, nil)
	if err != nil {
		t.Fatalf("Failed to read with all fields: %v", err)
	}

	if record == nil {
		t.Fatal("Record is nil")
	}

	model, _ := reg.Get("res.users")
	expectedFieldCount := len(model.Fields()) // Get actual field count from registry

	if len(record) != expectedFieldCount {
		t.Errorf("Expected %d fields, got %d for record: %+v", expectedFieldCount, len(record), record)
	}

	for fieldName := range model.Fields() {
		if _, ok := record[fieldName]; !ok {
			t.Errorf("Expected field '%s' not found in record", fieldName)
		}
	}
}
