package operations

import (
	"context"
	"testing"

	"github.com/odoo-core/platform/internal/orm/registry"
	"github.com/odoo-core/platform/internal/testutil"
)

func TestRead(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	// Register test model manually to avoid import cycle
	reg.Register(&registry.Model{
		Name:  "res.users",
		Table: "res_users",
		Fields: map[string]*registry.Field{
			"id":    {Name: "id", Type: "integer"},
			"name":  {Name: "name", Type: "char"},
			"login": {Name: "login", Type: "char"},
		},
	})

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
	}
}

func TestReadOne(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	// Register test model manually to avoid import cycle
	reg.Register(&registry.Model{
		Name:  "res.users",
		Table: "res_users",
		Fields: map[string]*registry.Field{
			"id":    {Name: "id", Type: "integer"},
			"name":  {Name: "name", Type: "char"},
			"login": {Name: "login", Type: "char"},
		},
	})

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Read user
	record, err := ReadOne(ctx, pool, reg, "res.users", "res_users", id, []string{"id", "name", "login"})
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
		if recordIDFloat, ok := record["id"].(float64); ok {
			recordID = int64(recordIDFloat)
		} else {
			t.Fatal("Record ID is not int64 or float64")
		}
	}

	if recordID != id {
		t.Errorf("Expected ID %d, got %d", id, recordID)
	}
}

func TestReadEmptyIDs(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	// Register test model manually to avoid import cycle
	reg.Register(&registry.Model{
		Name:  "res.users",
		Table: "res_users",
		Fields: map[string]*registry.Field{
			"id":    {Name: "id", Type: "integer"},
			"name":  {Name: "name", Type: "char"},
			"login": {Name: "login", Type: "char"},
		},
	})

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
	// Register test model manually to avoid import cycle
	reg.Register(&registry.Model{
		Name:  "res.users",
		Table: "res_users",
		Fields: map[string]*registry.Field{
			"id":    {Name: "id", Type: "integer"},
			"name":  {Name: "name", Type: "char"},
			"login": {Name: "login", Type: "char"},
		},
	})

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
	// Register test model manually to avoid import cycle
	reg.Register(&registry.Model{
		Name:  "res.users",
		Table: "res_users",
		Fields: map[string]*registry.Field{
			"id":    {Name: "id", Type: "integer"},
			"name":  {Name: "name", Type: "char"},
			"login": {Name: "login", Type: "char"},
		},
	})

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Read with all fields (should include computed fields if any)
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

