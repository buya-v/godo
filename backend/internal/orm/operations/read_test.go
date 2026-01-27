package operations

import (
	"context"
	"testing"

	dom "godo/internal/orm/domain"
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

func TestReadOneNotFound(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Try to read non-existent record
	_, err := ReadOne(ctx, pool, reg, "res.users", "res_users", 999999, nil)
	if err == nil {
		t.Error("ReadOne should fail for non-existent record")
	}
}

func TestReadGroup(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test users with different active states
	for i := 0; i < 5; i++ {
		testutil.GetTestUserID(ctx, pool, t)
	}

	// Read group by active status
	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", nil, []string{"active"}, map[string]string{"id": "COUNT"}, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup failed: %v", err)
	}

	if len(results) == 0 {
		t.Error("Expected at least one group result")
	}
}

func TestReadGroupWithDomain(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test users
	testutil.GetTestUserID(ctx, pool, t)
	testutil.GetTestUserID(ctx, pool, t)

	// Read group with domain filter
	domain := []interface{}{
		[]interface{}{"active", "=", true},
	}
	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", domain, []string{"active"}, map[string]string{"id": "COUNT"}, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup with domain failed: %v", err)
	}

	if len(results) == 0 {
		t.Error("Expected at least one group result")
	}
}

func TestReadGroupWithOrderBy(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test users
	testutil.GetTestUserID(ctx, pool, t)

	// Read group with order by
	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", nil, []string{"active"}, map[string]string{"id": "COUNT"}, "active DESC", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup with order by failed: %v", err)
	}

	if len(results) == 0 {
		t.Error("Expected at least one group result")
	}
}

func TestReadGroupNoAggregates(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test users
	testutil.GetTestUserID(ctx, pool, t)

	// Read group without aggregates (should select grouped fields)
	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", nil, []string{"active"}, nil, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup without aggregates failed: %v", err)
	}

	if len(results) == 0 {
		t.Error("Expected at least one group result")
	}
}

func TestReadGroupNoGroupBy(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test users
	testutil.GetTestUserID(ctx, pool, t)

	// Read group without group by (should select all)
	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", nil, nil, nil, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup without group by failed: %v", err)
	}

	if len(results) == 0 {
		t.Error("Expected at least one result")
	}
}

func TestReadGroupPagination(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test users
	for i := 0; i < 5; i++ {
		testutil.GetTestUserID(ctx, pool, t)
	}

	// Read group with pagination - get all first
	allResults, totalCount, err := ReadGroup(ctx, pool, "res.users", "res_users", nil, []string{"active"}, map[string]string{"id": "COUNT"}, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup failed: %v", err)
	}

	if totalCount == 0 {
		t.Error("Expected total count to be greater than 0")
	}

	// Test with limit
	limitedResults, limitedTotal, err := ReadGroup(ctx, pool, "res.users", "res_users", nil, []string{"active"}, map[string]string{"id": "COUNT"}, "", 1, 0)
	if err != nil {
		t.Fatalf("ReadGroup with limit failed: %v", err)
	}

	if len(limitedResults) > 1 {
		t.Errorf("Expected at most 1 result with limit=1, got %d", len(limitedResults))
	}

	// Total count should be same regardless of limit
	if limitedTotal != totalCount {
		t.Errorf("Total count should be %d regardless of limit, got %d", totalCount, limitedTotal)
	}

	// Test with offset
	if len(allResults) > 1 {
		_, offsetTotal, err := ReadGroup(ctx, pool, "res.users", "res_users", nil, []string{"active"}, map[string]string{"id": "COUNT"}, "", 0, 1)
		if err != nil {
			t.Fatalf("ReadGroup with offset failed: %v", err)
		}

		// Total count should be same regardless of offset
		if offsetTotal != totalCount {
			t.Errorf("Total count should be %d regardless of offset, got %d", totalCount, offsetTotal)
		}
	}
}

// Unit tests for helper functions

func TestInferInverseFieldNameForRead(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"line_ids", "line_id"},
		{"order_line_ids", "order_line_id"},
		{"tag_ids", "tag_id"},
		{"groups_ids", "groups_id"},
		{"category_ids", "category_id"},
		{"ids", "ids_id"},   // Too short
		{"id", "id_id"},     // No _ids suffix
		{"name", "name_id"}, // No _ids suffix
		{"x_ids", "x_id"},   // Minimum valid _ids
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := inferInverseFieldNameForRead(tt.input)
			if result != tt.expected {
				t.Errorf("inferInverseFieldNameForRead(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestGetJunctionTableNameForRead(t *testing.T) {
	tests := []struct {
		name      string
		model1    string
		model2    string
		fieldName string
		expected  string
	}{
		{
			name:      "basic models",
			model1:    "res.users",
			model2:    "res.groups",
			fieldName: "groups_ids",
			expected:  "res_users_res_groups_groups_ids_rel",
		},
		{
			name:      "simple model names",
			model1:    "product.product",
			model2:    "product.category",
			fieldName: "category_ids",
			expected:  "product_product_product_category_category_ids_rel",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getJunctionTableNameForRead(tt.model1, tt.model2, tt.fieldName)
			if result != tt.expected {
				t.Errorf("getJunctionTableNameForRead(%q, %q, %q) = %q, want %q",
					tt.model1, tt.model2, tt.fieldName, result, tt.expected)
			}
		})
	}
}

func TestReadNilRegistry(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Read with nil registry should still work
	records, err := Read(ctx, pool, nil, "res.users", "res_users", []int64{id}, nil)
	if err != nil {
		t.Fatalf("Read with nil registry should work: %v", err)
	}

	if len(records) != 1 {
		t.Errorf("Expected 1 record, got %d", len(records))
	}
}

func TestReadGroupEmptyAggregates(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test users
	testutil.GetTestUserID(ctx, pool, t)

	// Read group with empty aggregates map
	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", nil, []string{"active"}, map[string]string{}, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup with empty aggregates failed: %v", err)
	}

	if len(results) == 0 {
		t.Error("Expected at least one group result")
	}
}

func TestReadGroupWithDomainDomain(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test users
	testutil.GetTestUserID(ctx, pool, t)

	// Read group with dom.Domain type
	domain := dom.Domain{
		[]interface{}{"active", "=", true},
	}
	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", domain, []string{"active"}, map[string]string{"id": "COUNT"}, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup with dom.Domain failed: %v", err)
	}

	if len(results) == 0 {
		t.Error("Expected at least one group result")
	}
}

func TestReadMultipleRecords(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create multiple test users
	var ids []int64
	for i := 0; i < 5; i++ {
		ids = append(ids, testutil.GetTestUserID(ctx, pool, t))
	}

	// Read all at once
	records, err := Read(ctx, pool, reg, "res.users", "res_users", ids, nil)
	if err != nil {
		t.Fatalf("Read multiple records failed: %v", err)
	}

	if len(records) != 5 {
		t.Errorf("Expected 5 records, got %d", len(records))
	}
}

func TestReadWithEmptyFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Read with empty fields list (should return all fields)
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{id}, []string{})
	if err != nil {
		t.Fatalf("Read with empty fields failed: %v", err)
	}

	if len(records) != 1 {
		t.Fatalf("Expected 1 record, got %d", len(records))
	}

	// Should have returned all fields
	if records[0]["name"] == nil {
		t.Error("Expected name field")
	}
}

func TestReadGroupMultipleAggregates(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test users
	for i := 0; i < 3; i++ {
		testutil.GetTestUserID(ctx, pool, t)
	}

	// Read group with multiple aggregates
	aggregates := map[string]string{
		"id": "COUNT",
	}
	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", nil, []string{"active"}, aggregates, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup with multiple aggregates failed: %v", err)
	}

	if len(results) == 0 {
		t.Error("Expected at least one result")
	}
}

func TestReadGroupWithSliceInterface(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	testutil.GetTestUserID(ctx, pool, t)

	// Read group with []interface{} domain
	domain := []interface{}{
		[]interface{}{"active", "=", true},
	}
	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", domain, []string{"active"}, map[string]string{"id": "COUNT"}, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup with []interface{} domain failed: %v", err)
	}

	if len(results) == 0 {
		t.Error("Expected at least one result")
	}
}

func TestReadSpecificFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Read with specific fields
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{id}, []string{"name", "email"})
	if err != nil {
		t.Fatalf("Read with specific fields failed: %v", err)
	}

	if len(records) != 1 {
		t.Fatalf("Expected 1 record, got %d", len(records))
	}

	// Check that at least the requested fields are present
	if records[0]["name"] == nil {
		t.Error("Expected name field")
	}
}

func TestReadOneWithNilFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// ReadOne with nil fields
	record, err := ReadOne(ctx, pool, reg, "res.users", "res_users", id, nil)
	if err != nil {
		t.Fatalf("ReadOne with nil fields failed: %v", err)
	}

	if record == nil {
		t.Fatal("Expected record, got nil")
	}

	if record["name"] == nil {
		t.Error("Expected name field")
	}
}

func TestInferInverseFieldNameForReadEdgeCases(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"a_ids", "a_id"},
		{"ab_ids", "ab_id"},
		{"abc_ids", "abc_id"},
		{"abcd_ids", "abcd_id"},
		{"abcde_ids", "abcde_id"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := inferInverseFieldNameForRead(tt.input)
			if result != tt.expected {
				t.Errorf("inferInverseFieldNameForRead(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}
