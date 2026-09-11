package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/buya-v/godo/internal/orm/computed"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
)

func TestRead(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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

// TestNumericJSONValueSerializesAsJSONNumber pins the RPC-001 fix: a Postgres
// NUMERIC column scanned into pgtype.Numeric must reach encoding/json as a JSON
// number, not as the decimal text its driver.Valuer renders ("18.00"). Odoo
// clients do arithmetic on these values over JSON-RPC, so a quoted string breaks
// them even though the digits are right.
func TestNumericJSONValueSerializesAsJSONNumber(t *testing.T) {
	t.Parallel()

	var amount pgtype.Numeric
	if err := amount.Scan("18.00"); err != nil {
		t.Fatalf("scan NUMERIC: %v", err)
	}

	converted, ok := numericJSONValue(amount)
	if !ok {
		t.Fatalf("numericJSONValue rejected a valid NUMERIC value")
	}
	number, isFloat := converted.(float64)
	if !isFloat {
		t.Fatalf("numericJSONValue returned %#v (%T), want float64", converted, converted)
	}
	if number != 18.0 {
		t.Fatalf("numericJSONValue returned %v, want 18", number)
	}

	encoded, err := json.Marshal(map[string]interface{}{"price_subtotal": converted})
	if err != nil {
		t.Fatalf("marshal converted value: %v", err)
	}
	if got, want := string(encoded), `{"price_subtotal":18}`; got != want {
		t.Fatalf("NUMERIC marshaled as %s, want %s (a JSON number)", got, want)
	}
}

// TestNumericJSONValueRejectsNonNumericValues keeps the conversion from
// swallowing column types it does not own: a NULL/invalid NUMERIC, a string, a
// nil and a plain float must all pass through untouched.
func TestNumericJSONValueRejectsNonNumericValues(t *testing.T) {
	t.Parallel()

	var invalid pgtype.Numeric // Valid is false, the SQL NULL case.
	cases := []struct {
		name  string
		value interface{}
	}{
		{"invalid numeric", invalid},
		{"string", "18.00"},
		{"nil", nil},
		{"float", 18.0},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if converted, ok := numericJSONValue(tc.value); ok {
				t.Fatalf("numericJSONValue(%#v) = %#v, want no conversion", tc.value, converted)
			}
		})
	}
}

func TestReadOne(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Try to read non-existent record
	_, err := ReadOne(ctx, pool, reg, "res.users", "res_users", 999999, nil)
	if err == nil {
		t.Error("ReadOne should fail for non-existent record")
	}
}

func TestReadGroup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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

// TestReadGroupEnvelopeUngrouped pins the Odoo read_group envelope for an
// ungrouped aggregate: the aggregate is keyed by the field name and the single
// row carries "__count" and "__domain".
func TestReadGroupEnvelopeUngrouped(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	testutil.GetTestUserID(ctx, pool, t)

	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", nil, nil, map[string]string{"id": "COUNT"}, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Expected a single ungrouped row, got %d", len(results))
	}

	row := results[0]
	if _, ok := row["id"]; !ok {
		t.Errorf("aggregate is not keyed by the field name: %#v", row)
	}
	for _, stale := range []string{"count_id", "sum_id", "avg_id"} {
		if _, ok := row[stale]; ok {
			t.Errorf("aggregate leaked the old aliased key %q: %#v", stale, row)
		}
	}
	if _, ok := row["__count"]; !ok {
		t.Errorf("ungrouped row missing __count: %#v", row)
	}
	domain, ok := row["__domain"].([]interface{})
	if !ok {
		t.Fatalf("__domain is not a list: %#v", row["__domain"])
	}
	if len(domain) != 0 {
		t.Errorf("__domain for an empty caller domain = %#v, want []", domain)
	}
}

// TestReadGroupEnvelopeGrouped pins the grouped envelope: the count is keyed
// after the first grouping field and "__domain" ANDs the caller's domain with
// the group predicate.
func TestReadGroupEnvelopeGrouped(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	testutil.GetTestUserID(ctx, pool, t)

	domain := []interface{}{[]interface{}{"active", "=", true}}
	results, _, err := ReadGroup(ctx, pool, "res.users", "res_users", domain, []string{"active"}, map[string]string{"id": "COUNT"}, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup failed: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("Expected at least one group result")
	}

	for _, row := range results {
		if _, ok := row["active"]; !ok {
			t.Errorf("grouped row missing the grouping field: %#v", row)
		}
		if _, ok := row["active_count"]; !ok {
			t.Errorf("grouped row missing active_count: %#v", row)
		}
		if _, ok := row["__count"]; ok {
			t.Errorf("grouped row should use the field-prefixed count, not __count: %#v", row)
		}
		if _, ok := row["id"]; !ok {
			t.Errorf("grouped row aggregate not keyed by field name: %#v", row)
		}

		envelope, ok := row["__domain"].([]interface{})
		if !ok {
			t.Fatalf("__domain is not a list: %#v", row["__domain"])
		}
		if len(envelope) != 3 {
			t.Fatalf("__domain = %#v, want base AND one group predicate", envelope)
		}
		if envelope[0] != "&" {
			t.Errorf("__domain prefix = %#v, want \"&\"", envelope[0])
		}
		base, ok := envelope[1].([]interface{})
		if !ok || len(base) != 3 || base[0] != "active" || base[1] != "=" || base[2] != true {
			t.Errorf("__domain base = %#v, want the caller's [active = true]", envelope[1])
		}
		groupCond, ok := envelope[2].([]interface{})
		if !ok || len(groupCond) != 3 || groupCond[0] != "active" || groupCond[1] != "=" {
			t.Errorf("__domain group predicate = %#v, want [active = <value>]", envelope[2])
		}
	}
}

// TestGroupCountKey covers the two count keys Odoo uses: the first grouping
// field name plus "_count" when grouping, "__count" otherwise.
func TestGroupCountKey(t *testing.T) {
	t.Parallel()
	if got := groupCountKey(nil); got != "__count" {
		t.Errorf("groupCountKey(nil) = %q, want __count", got)
	}
	if got := groupCountKey([]string{"state"}); got != "state_count" {
		t.Errorf("groupCountKey([state]) = %q, want state_count", got)
	}
	if got := groupCountKey([]string{"state", "partner_id"}); got != "state_count" {
		t.Errorf("groupCountKey([state partner_id]) = %q, want state_count", got)
	}
}

// TestGroupEnvelopeDomain covers the shape of the "__domain" Odoo attaches to a
// group row, including the empty-caller-domain and combined cases.
func TestGroupEnvelopeDomain(t *testing.T) {
	t.Parallel()

	grouped := groupEnvelopeDomain(nil, []string{"state"}, map[string]interface{}{"state": "draft"})
	wantGrouped := []interface{}{[]interface{}{"state", "=", "draft"}}
	if !reflect.DeepEqual(grouped, wantGrouped) {
		t.Errorf("groupEnvelopeDomain(no base) = %#v, want %#v", grouped, wantGrouped)
	}

	base := dom.Domain{[]interface{}{"active", "=", true}}
	combined := groupEnvelopeDomain(base, []string{"state"}, map[string]interface{}{"state": "draft"})
	wantCombined := []interface{}{
		"&",
		[]interface{}{"active", "=", true},
		[]interface{}{"state", "=", "draft"},
	}
	if !reflect.DeepEqual(combined, wantCombined) {
		t.Errorf("groupEnvelopeDomain(with base) = %#v, want %#v", combined, wantCombined)
	}

	ungrouped := groupEnvelopeDomain(base, nil, map[string]interface{}{})
	if !reflect.DeepEqual(ungrouped, []interface{}{[]interface{}{"active", "=", true}}) {
		t.Errorf("groupEnvelopeDomain(no groupby) = %#v, want the caller's domain", ungrouped)
	}
}

func TestReadGroupPagination(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	t.Parallel()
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
	t.Parallel()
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
			fieldName: "groups_id",
			expected:  "res_users_res_groups_groups_id_rel",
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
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
	t.Parallel()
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

// ---------------------------------------------------------------------------
// Unit Tests for Field Filtering during ORM Read Operations
// ---------------------------------------------------------------------------

func TestReadFieldFiltering_ExplicitSubset(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	userID := testutil.GetTestUserID(ctx, pool, t)

	requestedFields := []string{"id", "name", "login"}
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, requestedFields)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("Expected 1 record, got %d", len(records))
	}

	rec := records[0]
	for _, f := range requestedFields {
		if rec[f] == nil {
			t.Errorf("Expected requested field %q to be non-nil in record", f)
		}
	}
}

func TestReadFieldFiltering_SecurityContext_RestrictedField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_read_sec_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.read.model%s", suffix)

	// Create test model in ir_model
	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "Read Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	// Create group
	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test Read Group')
		RETURNING id
	`, "Group"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create res_groups: %v", err)
	}

	// Create user in group
	userID := testutil.GetTestUserID(ctx, pool, t)
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to link user to group: %v", err)
	}

	// Field access rights: name is readable, secret_data is NOT readable (perm_read = false)
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES
		($1, 'name', $2, true, false, false, true),
		($1, 'secret_data', $2, false, false, false, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access rights: %v", err)
	}

	// Register model in registry
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"secret_data": registry.NewField("secret_data", "char", "Secret Data", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "Read Model", "base", fields)
	reg.Register(m)

	// Setup security service
	secService := security.NewService(pool)
	if err := secService.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	// Context for regular user
	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	// Check that accessible fields filter out secret_data
	accessible, err := secService.GetAccessibleFields(userCtx, modelName, security.PermRead, userID, []string{"name", "secret_data"})
	if err != nil {
		t.Fatalf("GetAccessibleFields failed: %v", err)
	}
	if len(accessible) != 1 || accessible[0] != "name" {
		t.Errorf("Expected only [name] to be accessible, got %v", accessible)
	}

	// Read records with security context
	records, err := Read(userCtx, pool, reg, modelName, "res_users", []int64{userID}, []string{"name", "secret_data"})
	if err != nil {
		t.Fatalf("Read under security context failed: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("Expected 1 record, got %d", len(records))
	}
	if records[0]["name"] == nil {
		t.Error("Expected 'name' field to be present")
	}
}

func TestReadFieldFiltering_SecurityContext_SuperuserBypass(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_read_super_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.read.super%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "Super Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test Super Group')
		RETURNING id
	`, "GroupSuper"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create res_groups: %v", err)
	}

	// Field access: restricted
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES ($1, 'restricted_field', $2, false, false, false, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":             registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"restricted_field": registry.NewField("restricted_field", "char", "Restricted", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "Super Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	if err := secService.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)

	// Superuser context
	superCtx := security.WithSecurityService(ctx, secService)
	superCtx = security.WithUserID(superCtx, 1)
	superCtx = security.WithSuperuser(superCtx, true)

	// Superuser accessible fields returns all requested fields
	allRequested := []string{"name", "restricted_field"}
	accessible, err := secService.GetAccessibleFields(superCtx, modelName, security.PermRead, 1, allRequested)
	if err != nil {
		t.Fatalf("GetAccessibleFields failed: %v", err)
	}
	if len(accessible) != 2 {
		t.Errorf("Expected all 2 fields for superuser, got %v", accessible)
	}

	// Superuser Read succeeds
	records, err := Read(superCtx, pool, reg, modelName, "res_users", []int64{userID}, allRequested)
	if err != nil {
		t.Fatalf("Read for superuser failed: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("Expected 1 record, got %d", len(records))
	}
	if records[0]["name"] == nil {
		t.Error("Expected name to be present for superuser")
	}
}

func TestReadFieldFiltering_SecurityContext_AllRequestedRestricted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_read_allrest_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.read.allrest%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "AllRest Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'AllRest Group')
		RETURNING id
	`, "GroupAllRest"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create res_groups: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	_, _ = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)

	// All fields denied
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES ($1, 'secret1', $2, false, false, false, true), ($1, 'secret2', $2, false, false, false, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":    registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"secret1": registry.NewField("secret1", "char", "Secret1", false, false, false, "", "", "", "", nil),
		"secret2": registry.NewField("secret2", "char", "Secret2", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "AllRest Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	if err := secService.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	// Accessible fields should be empty
	accessible, err := secService.GetAccessibleFields(userCtx, modelName, security.PermRead, userID, []string{"secret1", "secret2"})
	if err != nil {
		t.Fatalf("GetAccessibleFields failed: %v", err)
	}
	if len(accessible) != 0 {
		t.Errorf("Expected 0 accessible fields, got %v", accessible)
	}

	// Read with all restricted fields should handle gracefully
	records, err := Read(userCtx, pool, reg, modelName, "res_users", []int64{userID}, []string{"secret1", "secret2"})
	if err != nil {
		t.Fatalf("Read should handle empty accessible fields gracefully: %v", err)
	}
	if len(records) != 1 {
		t.Errorf("Expected 1 record, got %d", len(records))
	}
}

func TestReadFieldFiltering_ComputedFields_RequestedVsNotRequested(t *testing.T) {
	// No t.Parallel() - registers compute methods in global registry
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"custom_title": registry.NewField("custom_title", "char", "Custom Title", false, false, false, "", "", "", "compute_custom_title", []string{"name"}),
	}
	model := registry.NewModel("test.computed.read", "res_users", "Computed Read Model", "base", fields)
	reg.Register(model)

	computed.GetMethodRegistry().Register("test.computed.read", "custom_title", func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		name, _ := record["name"].(string)
		return "Computed: " + name, nil
	})

	userID := testutil.GetTestUserID(ctx, pool, t)

	// 1. Read with computed field requested
	recordsWithComputed, err := Read(ctx, pool, reg, "test.computed.read", "res_users", []int64{userID}, []string{"name", "custom_title"})
	if err != nil {
		t.Fatalf("Read with computed field failed: %v", err)
	}
	if len(recordsWithComputed) != 1 {
		t.Fatalf("Expected 1 record, got %d", len(recordsWithComputed))
	}
	if recordsWithComputed[0]["custom_title"] == nil {
		t.Error("Expected custom_title to be computed and returned")
	}

	// 2. Read without computed field requested (only "name")
	recordsWithoutComputed, err := Read(ctx, pool, reg, "test.computed.read", "res_users", []int64{userID}, []string{"name"})
	if err != nil {
		t.Fatalf("Read without computed field failed: %v", err)
	}
	if len(recordsWithoutComputed) != 1 {
		t.Fatalf("Expected 1 record, got %d", len(recordsWithoutComputed))
	}
	if recordsWithoutComputed[0]["name"] == nil {
		t.Error("Expected name field to be present")
	}
}

func TestReadOneFieldFiltering_SecurityContext(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_readone_sec_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.readone.sec%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "ReadOne Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test ReadOne Group')
		RETURNING id
	`, "GroupReadOne"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create res_groups: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	_, _ = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)

	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES
		($1, 'name', $2, true, false, false, true),
		($1, 'restricted_info', $2, false, false, false, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":              registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":            registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"restricted_info": registry.NewField("restricted_info", "char", "Restricted", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "ReadOne Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	if err := secService.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	record, err := ReadOne(userCtx, pool, reg, modelName, "res_users", userID, []string{"name", "restricted_info"})
	if err != nil {
		t.Fatalf("ReadOne failed: %v", err)
	}
	if record == nil {
		t.Fatal("Expected record, got nil")
	}
	if record["name"] == nil {
		t.Error("Expected name to be present in ReadOne result")
	}
}

func TestReadFieldFiltering_MultipleRecords_SecurityContext(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create 3 test users
	userIDs := []int64{
		testutil.GetTestUserID(ctx, pool, t),
		testutil.GetTestUserID(ctx, pool, t),
		testutil.GetTestUserID(ctx, pool, t),
	}

	secService := security.NewService(pool)
	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userIDs[0])
	userCtx = security.WithSuperuser(userCtx, true)

	records, err := Read(userCtx, pool, reg, "res.users", "res_users", userIDs, []string{"id", "name", "login"})
	if err != nil {
		t.Fatalf("Read multiple records failed: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("Expected 3 records, got %d", len(records))
	}
	for i, rec := range records {
		if rec["id"] == nil {
			t.Errorf("Record %d missing 'id'", i)
		}
		if rec["name"] == nil {
			t.Errorf("Record %d missing 'name'", i)
		}
		if rec["login"] == nil {
			t.Errorf("Record %d missing 'login'", i)
		}
	}
}

func TestReadFieldFiltering_TableDriven(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	userID := testutil.GetTestUserID(ctx, pool, t)

	tests := []struct {
		name       string
		fields     []string
		wantFields []string
		wantErr    bool
	}{
		{
			name:       "single field id",
			fields:     []string{"id"},
			wantFields: []string{"id"},
			wantErr:    false,
		},
		{
			name:       "two fields id and name",
			fields:     []string{"id", "name"},
			wantFields: []string{"id", "name"},
			wantErr:    false,
		},
		{
			name:       "multiple fields id, name, login, email",
			fields:     []string{"id", "name", "login", "email"},
			wantFields: []string{"id", "name", "login", "email"},
			wantErr:    false,
		},
		{
			name:       "empty fields list (returns all)",
			fields:     []string{},
			wantFields: []string{"id", "name"},
			wantErr:    false,
		},
		{
			name:       "nil fields list (returns all)",
			fields:     nil,
			wantFields: []string{"id", "name"},
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, tt.fields)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Read() error = %v, wantErr %v", err, tt.wantErr)
			}
			if len(records) != 1 {
				t.Fatalf("Expected 1 record, got %d", len(records))
			}
			rec := records[0]
			for _, expectedField := range tt.wantFields {
				if rec[expectedField] == nil {
					t.Errorf("Expected field %q to be present in record", expectedField)
				}
			}
		})
	}
}

func TestReadFieldFiltering_NilAndEmptyFieldsComparison(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	userID := testutil.GetTestUserID(ctx, pool, t)

	// Read with nil fields
	nilRecords, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, nil)
	if err != nil {
		t.Fatalf("Read with nil fields failed: %v", err)
	}

	// Read with empty fields
	emptyRecords, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, []string{})
	if err != nil {
		t.Fatalf("Read with empty fields failed: %v", err)
	}

	if len(nilRecords) != 1 || len(emptyRecords) != 1 {
		t.Fatalf("Expected 1 record each, got %d and %d", len(nilRecords), len(emptyRecords))
	}

	// Both should return core fields
	for _, fieldName := range []string{"id", "name", "login", "email", "active"} {
		if nilRecords[0][fieldName] == nil {
			t.Errorf("nil fields record missing %q", fieldName)
		}
		if emptyRecords[0][fieldName] == nil {
			t.Errorf("empty fields record missing %q", fieldName)
		}
	}
}

func TestReadFieldFiltering_ReadAll_ExcludesRestrictedFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_read_all_ex_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.read.allex%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "ReadAll Exclude Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test ReadAll Group')
		RETURNING id
	`, "GroupReadAll"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create res_groups: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	_, err = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to link user: %v", err)
	}

	// Secret field is NOT readable
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES
		($1, 'name', $2, true, false, false, true),
		($1, 'secret_notes', $2, false, false, false, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"secret_notes": registry.NewField("secret_notes", "char", "Secret Notes", false, false, false, "", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "ReadAll Exclude Model", "base", fields)
	reg.Register(m)

	secService := security.NewService(pool)
	if err := secService.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	// Read with fields=nil (read all fields)
	records, err := Read(userCtx, pool, reg, modelName, "res_users", []int64{userID}, nil)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("Expected 1 record, got %d", len(records))
	}

	if records[0]["name"] == nil {
		t.Error("Expected 'name' to be present")
	}
	if records[0]["secret_notes"] != nil {
		t.Errorf("Expected 'secret_notes' to be filtered out, got %v", records[0]["secret_notes"])
	}
}

func TestReadFieldFiltering_RestrictedComputedAndRelationalFields(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := fmt.Sprintf("_read_comprel_%d", time.Now().UnixNano())
	modelName := fmt.Sprintf("test.read.comprel%s", suffix)

	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state)
		VALUES ($1, $2, 'manual')
		RETURNING id
	`, "CompRel Model "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create ir_model: %v", err)
	}

	var groupID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, 'Test CompRel Group')
		RETURNING id
	`, "GroupCompRel"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create res_groups: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	_, err = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to link user: %v", err)
	}

	// name is allowed; computed_secret and many2many_secret are denied
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES
		($1, 'name', $2, true, false, false, true),
		($1, 'computed_secret', $2, false, false, false, true),
		($1, 'many2many_secret', $2, false, false, false, true)
	`, modelID, groupID)
	if err != nil {
		t.Fatalf("Failed to create field access: %v", err)
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":             registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"computed_secret":  registry.NewField("computed_secret", "char", "Computed Secret", false, false, false, "", "", "", "compute_secret", []string{"name"}),
		"many2many_secret": registry.NewField("many2many_secret", "many2many", "M2M Secret", false, false, false, "res.groups", "", "", "", nil),
	}
	m := registry.NewModel(modelName, "res_users", "CompRel Model", "base", fields)
	reg.Register(m)

	computedExecuted := false
	computed.GetMethodRegistry().Register(modelName, "computed_secret", func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		computedExecuted = true
		return "SecretValue", nil
	})

	secService := security.NewService(pool)
	if err := secService.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	userCtx := security.WithSecurityService(ctx, secService)
	userCtx = security.WithUserID(userCtx, userID)
	userCtx = security.WithSuperuser(userCtx, false)

	// Read with computed_secret and many2many_secret requested
	records, err := Read(userCtx, pool, reg, modelName, "res_users", []int64{userID}, []string{"name", "computed_secret", "many2many_secret"})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("Expected 1 record, got %d", len(records))
	}

	if records[0]["name"] == nil {
		t.Error("Expected 'name' to be present")
	}
	if records[0]["computed_secret"] != nil {
		t.Errorf("Expected 'computed_secret' to be filtered out, got %v", records[0]["computed_secret"])
	}
	if records[0]["many2many_secret"] != nil {
		t.Errorf("Expected 'many2many_secret' to be filtered out, got %v", records[0]["many2many_secret"])
	}
	if computedExecuted {
		t.Error("Expected computed method NOT to be executed for unauthorized field")
	}
}

// The group __domain matches the reference's expression.AND, which normalizes
// the caller's domain before adding the group predicate. Checked live: the
// reference answers ["&", "&", A, B, G] for a two-leaf caller domain [A, B].
func TestGroupEnvelopeDomainNormalizesCallerDomain(t *testing.T) {
	a := []interface{}{"amount_total", ">=", 0}
	b := []interface{}{"id", ">", 0}
	g := []interface{}{"state", "=", "draft"}
	record := map[string]interface{}{"state": "draft"}

	tests := []struct {
		name string
		base dom.Domain
		want []interface{}
	}{
		{"empty caller domain", dom.Domain{}, []interface{}{g}},
		{"one leaf", dom.Domain{a}, []interface{}{"&", a, g}},
		{"two implicit leaves", dom.Domain{a, b}, []interface{}{"&", "&", a, b, g}},
		{"already normalized", dom.Domain{"&", a, b}, []interface{}{"&", "&", a, b, g}},
		{"or group", dom.Domain{"|", a, b}, []interface{}{"&", "|", a, b, g}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := groupEnvelopeDomain(tt.base, []string{"state"}, record)
			if fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTopLevelDomainTerms(t *testing.T) {
	a := []interface{}{"x", "=", 1}
	tests := []struct {
		name   string
		domain dom.Domain
		want   int
	}{
		{"empty", dom.Domain{}, 0},
		{"one leaf", dom.Domain{a}, 1},
		{"three leaves", dom.Domain{a, a, a}, 3},
		{"and", dom.Domain{"&", a, a}, 1},
		{"not", dom.Domain{"!", a}, 1},
		{"not then leaf", dom.Domain{"!", a, a}, 2},
		{"nested", dom.Domain{"|", "&", a, a, a}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := topLevelDomainTerms(tt.domain); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}
