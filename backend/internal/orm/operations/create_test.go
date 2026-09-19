package operations

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

func TestCreate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	// Test creating a user
	uniqueLogin := fmt.Sprintf("testuser_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "Test User",
		"login":    uniqueLogin,
		"email":    "test@example.com",
		"password": "password123",
		"active":   true,
	}

	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values) // Pass reg
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	if id <= 0 {
		t.Errorf("Expected positive ID, got %d", id)
	}

	// Verify the record was created
	var name string
	var login string
	err = pool.QueryRow(ctx, "SELECT name, login FROM res_users WHERE id = $1", id).Scan(&name, &login)
	if err != nil {
		t.Fatalf("Failed to read created user: %v", err)
	}

	if name != "Test User" {
		t.Errorf("Expected name 'Test User', got '%s'", name)
	}

	if login != uniqueLogin {
		t.Errorf("Expected login '%s', got '%s'", uniqueLogin, login)
	}
}

func TestCreateWithTimestamps(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	uniqueLogin := fmt.Sprintf("testuser2_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":  "Test User",
		"login": uniqueLogin,
	}

	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values) // Pass reg
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Check timestamps were set
	var createdAt, updatedAt time.Time
	err = pool.QueryRow(ctx, "SELECT create_date, write_date FROM res_users WHERE id = $1", id).Scan(&createdAt, &updatedAt)
	if err != nil {
		t.Fatalf("Failed to read timestamps: %v", err)
	}

	if createdAt.IsZero() {
		t.Error("create_date should not be zero")
	}

	if updatedAt.IsZero() {
		t.Error("write_date should not be zero")
	}
}

func TestCreateMissingRequiredField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Missing required login field
	values := map[string]interface{}{
		"name":     "No Login",
		"password": "secret",
	}

	_, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values)
	if err == nil {
		t.Fatalf("expected error for missing required login, got none")
	}
}

func TestCreateWithComputedFieldDependency(t *testing.T) {
	// No t.Parallel() — mutates shared registry Fields() map
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Add display_name column if it doesn't exist
	_, _ = pool.Exec(ctx, `ALTER TABLE res_users ADD COLUMN IF NOT EXISTS display_name VARCHAR(255)`)

	// Add computed field display_name with depends on name/email
	fields := reg.MustGet("res.users").Fields()
	fields["display_name"] = registry.NewField("display_name", "char", "Display Name", false, false, false, "", "", "", "compute_display_name", []string{"name", "email"})

	computed.GetMethodRegistry().Register("res.users", "display_name", func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		name, _ := record["name"].(string)
		email, _ := record["email"].(string)
		if email != "" {
			return name + " <" + email + ">", nil
		}
		return name, nil
	})

	uniqueLogin := fmt.Sprintf("cf_user_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "CF User",
		"login":    uniqueLogin,
		"email":    "cf@test.com",
		"password": "password",
	}

	id, err := Create(ctx, pool, reg, computed.NewRecomputeManager(pool), constraint.NewValidator(pool), "res.users", "res_users", values)
	if err != nil {
		t.Fatalf("Failed to create with computed field: %v", err)
	}

	// Verify the record was created successfully
	if id <= 0 {
		t.Error("Expected positive ID")
	}

	// Verify basic fields were saved
	var name, email string
	if err := pool.QueryRow(ctx, "SELECT name, email FROM res_users WHERE id = $1", id).Scan(&name, &email); err != nil {
		t.Fatalf("Failed to read created user: %v", err)
	}

	if name != "CF User" {
		t.Errorf("Expected name 'CF User', got %q", name)
	}
	if email != "cf@test.com" {
		t.Errorf("Expected email 'cf@test.com', got %q", email)
	}

	// Note: Full computed field storage testing requires proper stored computed field setup
	// which is covered in the computed package tests
}

func TestCreateWithConstraints(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	validator := constraint.NewValidator(pool)

	// Add unique constraint on login
	validator.AddConstraint("res.users", &constraint.Constraint{
		Name:    "unique_login",
		Type:    constraint.TypeUnique,
		Fields:  []string{"login"},
		Message: "Login must be unique",
	})

	// Create first user with unique login
	uniqueLogin := fmt.Sprintf("uniqueuser_%d", time.Now().UnixNano())
	values1 := map[string]interface{}{
		"name":  "User 1",
		"login": uniqueLogin,
	}

	id1, err := Create(ctx, pool, reg, nil, validator, "res.users", "res_users", values1) // Pass reg
	if err != nil {
		t.Fatalf("Failed to create first user: %v", err)
	}

	if id1 <= 0 {
		t.Error("Expected positive ID")
	}

	// Try to create second user with same login (should fail)
	values2 := map[string]interface{}{
		"name":  "User 2",
		"login": uniqueLogin, // Duplicate login
	}

	_, err = Create(ctx, pool, reg, nil, validator, "res.users", "res_users", values2) // Pass reg
	if err == nil {
		t.Error("Expected error for duplicate login, got nil")
	}
	// The error message contains the constraint's custom Message, not the constraint name
	if err != nil && !strings.Contains(err.Error(), "Login must be unique") {
		t.Errorf("Expected 'Login must be unique' constraint error, got: %v", err)
	}
}

func TestCreateBatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	ts := time.Now().UnixNano()
	records := []map[string]interface{}{
		{
			"name":  "User 1",
			"login": fmt.Sprintf("user1_%d", ts),
		},
		{
			"name":  "User 2",
			"login": fmt.Sprintf("user2_%d", ts),
		},
		{
			"name":  "User 3",
			"login": fmt.Sprintf("user3_%d", ts),
		},
	}

	ids, err := CreateBatch(ctx, pool, reg, nil, nil, "res.users", "res_users", records) // Pass reg
	if err != nil {
		t.Fatalf("Failed to create batch: %v", err)
	}

	if len(ids) != 3 {
		t.Errorf("Expected 3 IDs, got %d", len(ids))
	}

	// Verify all records were created
	for i, id := range ids {
		if id <= 0 {
			t.Errorf("Expected positive ID for record %d, got %d", i, id)
		}
	}
}

func TestCreateRequiredField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg) // Register models correctly

	// Attempt to create user without 'name' (a required field)
	values := map[string]interface{}{
		"login": "nousername",
	}

	_, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values) // Pass reg
	if err == nil {
		t.Error("Expected error for missing required field, got nil")
	}
	// TODO: Enhance validation error checking to assert specific error message
}

// ValidateCreate tests

func TestValidateCreateNilRegistry(t *testing.T) {
	t.Parallel()
	values := map[string]interface{}{
		"name":  "Test",
		"login": "test",
	}

	// With nil registry, should return nil (no validation)
	err := ValidateCreate(context.Background(), nil, "res.users", values)
	if err != nil {
		t.Errorf("ValidateCreate with nil registry should not error: %v", err)
	}
}

func TestValidateCreateModelNotFound(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()

	values := map[string]interface{}{
		"name": "Test",
	}

	// Non-existent model should fail
	err := ValidateCreate(context.Background(), reg, "non.existent.model", values)
	if err == nil {
		t.Error("ValidateCreate should fail for non-existent model")
	}
	if !strings.Contains(err.Error(), "model") && !strings.Contains(err.Error(), "not found") {
		t.Errorf("Expected 'model not found' error, got: %v", err)
	}
}

func TestValidateCreateWithRequiredField(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Missing required field 'name'
	values := map[string]interface{}{
		"login": "test",
	}

	err := ValidateCreate(context.Background(), reg, "res.users", values)
	if err == nil {
		t.Error("ValidateCreate should fail for missing required field")
	}
	if !strings.Contains(err.Error(), "required") {
		t.Errorf("Expected 'required' error, got: %v", err)
	}
}

func TestValidateCreateWithEmptyValue(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Empty required field
	values := map[string]interface{}{
		"name":  "", // Empty string for required field
		"login": "test",
	}

	err := ValidateCreate(context.Background(), reg, "res.users", values)
	if err == nil {
		t.Error("ValidateCreate should fail for empty required field")
	}
}

func TestValidateCreateWithNilValue(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Nil required field
	values := map[string]interface{}{
		"name":  nil, // Nil for required field
		"login": "test",
	}

	err := ValidateCreate(context.Background(), reg, "res.users", values)
	if err == nil {
		t.Error("ValidateCreate should fail for nil required field")
	}
}

func TestValidateCreateValid(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// All required fields present
	values := map[string]interface{}{
		"name":  "Test User",
		"login": "testuser",
	}

	err := ValidateCreate(context.Background(), reg, "res.users", values)
	if err != nil {
		t.Errorf("ValidateCreate should succeed for valid values: %v", err)
	}
}

// allSameFields tests

func TestAllSameFieldsEmpty(t *testing.T) {
	t.Parallel()
	records := []map[string]interface{}{}
	result := allSameFields(records)
	if !result {
		t.Error("allSameFields should return true for empty slice")
	}
}

func TestAllSameFieldsSingle(t *testing.T) {
	t.Parallel()
	records := []map[string]interface{}{
		{"a": 1, "b": 2},
	}
	result := allSameFields(records)
	if !result {
		t.Error("allSameFields should return true for single record")
	}
}

func TestAllSameFieldsSame(t *testing.T) {
	t.Parallel()
	records := []map[string]interface{}{
		{"a": 1, "b": 2},
		{"a": 3, "b": 4},
		{"a": 5, "b": 6},
	}
	result := allSameFields(records)
	if !result {
		t.Error("allSameFields should return true for records with same fields")
	}
}

func TestAllSameFieldsDifferentCount(t *testing.T) {
	t.Parallel()
	records := []map[string]interface{}{
		{"a": 1, "b": 2},
		{"a": 3, "b": 4, "c": 5}, // Extra field
	}
	result := allSameFields(records)
	if result {
		t.Error("allSameFields should return false for records with different field counts")
	}
}

func TestAllSameFieldsDifferentKeys(t *testing.T) {
	t.Parallel()
	records := []map[string]interface{}{
		{"a": 1, "b": 2},
		{"a": 3, "c": 4}, // Different key 'c' instead of 'b'
	}
	result := allSameFields(records)
	if result {
		t.Error("allSameFields should return false for records with different keys")
	}
}

// Test CreateBatch with different record fields (non-optimized path)
func TestCreateBatchNonOptimized(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	ts := time.Now().UnixNano()
	// Records with different fields - forces non-optimized path
	records := []map[string]interface{}{
		{
			"name":  "User 1",
			"login": fmt.Sprintf("user1_%d", ts),
			"email": "user1@test.com",
		},
		{
			"name":  "User 2",
			"login": fmt.Sprintf("user2_%d", ts),
			// No email field - different field set
		},
	}

	ids, err := CreateBatch(ctx, pool, reg, nil, nil, "res.users", "res_users", records)
	if err != nil {
		t.Fatalf("Failed to create batch with different fields: %v", err)
	}

	if len(ids) != 2 {
		t.Errorf("Expected 2 IDs, got %d", len(ids))
	}
}

// Test Create with nil registry
func TestCreateNilRegistry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	uniqueLogin := fmt.Sprintf("nilreg_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "NilReg User",
		"login":    uniqueLogin,
		"password": "test",
	}

	// Create with nil registry should still work
	id, err := Create(ctx, pool, nil, nil, nil, "res.users", "res_users", values)
	if err != nil {
		t.Fatalf("Create with nil registry should work: %v", err)
	}

	if id <= 0 {
		t.Error("Expected positive ID")
	}
}

// Test CreateBatch empty
func TestCreateBatchEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	// Empty batch should return empty slice without error
	ids, err := CreateBatch(ctx, pool, reg, nil, nil, "res.users", "res_users", []map[string]interface{}{})
	if err != nil {
		t.Fatalf("CreateBatch with empty records should not error: %v", err)
	}

	if len(ids) != 0 {
		t.Errorf("Expected 0 IDs for empty batch, got %d", len(ids))
	}
}

// Test CreateBatch with single record (uses optimized path)
func TestCreateBatchSingle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	ts := time.Now().UnixNano()
	records := []map[string]interface{}{
		{
			"name":  "Single Batch User",
			"login": fmt.Sprintf("singlebatch_%d", ts),
		},
	}

	ids, err := CreateBatch(ctx, pool, reg, nil, nil, "res.users", "res_users", records)
	if err != nil {
		t.Fatalf("CreateBatch with single record failed: %v", err)
	}

	if len(ids) != 1 {
		t.Errorf("Expected 1 ID, got %d", len(ids))
	}

	if ids[0] <= 0 {
		t.Error("Expected positive ID")
	}
}

// Test CreateBatch optimized path (same fields)
func TestCreateBatchOptimized(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	ts := time.Now().UnixNano()
	// All records have the same fields - uses optimized batch insert
	records := []map[string]interface{}{
		{"name": "Opt1", "login": fmt.Sprintf("opt1_%d", ts)},
		{"name": "Opt2", "login": fmt.Sprintf("opt2_%d", ts)},
		{"name": "Opt3", "login": fmt.Sprintf("opt3_%d", ts)},
		{"name": "Opt4", "login": fmt.Sprintf("opt4_%d", ts)},
	}

	ids, err := CreateBatch(ctx, pool, reg, nil, nil, "res.users", "res_users", records)
	if err != nil {
		t.Fatalf("CreateBatch optimized failed: %v", err)
	}

	if len(ids) != 4 {
		t.Errorf("Expected 4 IDs, got %d", len(ids))
	}

	// Verify all IDs are unique
	seen := make(map[int64]bool)
	for _, id := range ids {
		if seen[id] {
			t.Error("Duplicate ID returned from batch insert")
		}
		seen[id] = true
	}
}

// Test Create with all field types
func TestCreateWithAllFieldTypes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	ts := time.Now().UnixNano()
	values := map[string]interface{}{
		"name":     "All Types User",
		"login":    fmt.Sprintf("alltypes_%d", ts),
		"email":    "alltypes@test.com",
		"password": "secret",
		"active":   true,
	}

	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values)
	if err != nil {
		t.Fatalf("Create with all field types failed: %v", err)
	}

	if id <= 0 {
		t.Error("Expected positive ID")
	}

	// Verify all fields
	var name, login, email, password string
	var active bool
	err = pool.QueryRow(ctx, "SELECT name, login, email, password, active FROM res_users WHERE id = $1", id).Scan(&name, &login, &email, &password, &active)
	if err != nil {
		t.Fatalf("Failed to read created record: %v", err)
	}

	if name != "All Types User" {
		t.Errorf("Expected name 'All Types User', got '%s'", name)
	}
	if email != "alltypes@test.com" {
		t.Errorf("Expected email 'alltypes@test.com', got '%s'", email)
	}
	if !active {
		t.Error("Expected active to be true")
	}
}

// Test Create without registry
func TestCreateWithoutRegistry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	ts := time.Now().UnixNano()
	values := map[string]interface{}{
		"name":     "No Registry User",
		"login":    fmt.Sprintf("noreg_%d", ts),
		"password": "test",
	}

	// Create without registry - skips validation
	id, err := Create(ctx, pool, nil, nil, nil, "res.users", "res_users", values)
	if err != nil {
		t.Fatalf("Create without registry failed: %v", err)
	}

	if id <= 0 {
		t.Error("Expected positive ID")
	}
}

// Test CreateBatch with nil registry
func TestCreateBatchNilRegistry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	ts := time.Now().UnixNano()
	records := []map[string]interface{}{
		{"name": "NoReg1", "login": fmt.Sprintf("noreg1_%d", ts), "password": "test"},
		{"name": "NoReg2", "login": fmt.Sprintf("noreg2_%d", ts), "password": "test"},
	}

	ids, err := CreateBatch(ctx, pool, nil, nil, nil, "res.users", "res_users", records)
	if err != nil {
		t.Fatalf("CreateBatch with nil registry failed: %v", err)
	}

	if len(ids) != 2 {
		t.Errorf("Expected 2 IDs, got %d", len(ids))
	}
}

// Test allSameFields with various scenarios
func TestAllSameFieldsNilValue(t *testing.T) {
	t.Parallel()
	records := []map[string]interface{}{
		{"a": 1, "b": nil},
		{"a": 2, "b": nil},
	}
	result := allSameFields(records)
	if !result {
		t.Error("allSameFields should return true for records with same fields including nil values")
	}
}

func TestAllSameFieldsManyRecords(t *testing.T) {
	t.Parallel()
	records := make([]map[string]interface{}, 100)
	for i := 0; i < 100; i++ {
		records[i] = map[string]interface{}{
			"field1": i,
			"field2": fmt.Sprintf("value%d", i),
		}
	}
	result := allSameFields(records)
	if !result {
		t.Error("allSameFields should return true for many records with same fields")
	}
}

func TestAllSameFieldsLastDifferent(t *testing.T) {
	t.Parallel()
	records := []map[string]interface{}{
		{"a": 1, "b": 2},
		{"a": 3, "b": 4},
		{"a": 5, "c": 6}, // Last one has different field
	}
	result := allSameFields(records)
	if result {
		t.Error("allSameFields should return false when last record has different fields")
	}
}

// Timestamp columns hold naive UTC, as in the reference. time.Now() is local,
// and a timestamp-without-zone column keeps its wall clock, so on a +08:00
// host create_date and write_date were stored eight hours ahead.
func TestIntegration_CreateAndWriteStampUTC(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	login := fmt.Sprintf("utc_stamp_%d", time.Now().UnixNano())
	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", map[string]interface{}{"name": "UTC Stamp", "login": login, "active": true})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE id = $1", id) })
	if err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{id}, map[string]interface{}{"name": "UTC Stamp 2"}); err != nil {
		t.Fatalf("write: %v", err)
	}

	var created, written time.Time
	if err := pool.QueryRow(ctx, "SELECT create_date, write_date FROM res_users WHERE id = $1", id).Scan(&created, &written); err != nil {
		t.Fatalf("read stamps: %v", err)
	}
	nowUTC := time.Now().UTC()
	for name, stamp := range map[string]time.Time{"create_date": created, "write_date": written} {
		// The column is naive; read its wall clock as UTC.
		wall := time.Date(stamp.Year(), stamp.Month(), stamp.Day(), stamp.Hour(), stamp.Minute(), stamp.Second(), stamp.Nanosecond(), time.UTC)
		if diff := nowUTC.Sub(wall); diff < -time.Minute || diff > time.Minute {
			t.Errorf("%s = %s, want within a minute of the UTC time %s", name, wall, nowUTC)
		}
	}
}

// ORM-002a: create_date and write_date must be gated on the model's declared
// fields exactly as create_uid and write_uid are. A model that does not declare
// the columns must not have them forced into its INSERT -- even when the
// physical table happens to carry them -- and a model that does declare them
// keeps the historical stamping. The INSERT text is observed directly so the
// omission is asserted, not merely inferred from the statement succeeding.
func TestCreateTimestampsGatedOnDeclaredFields(t *testing.T) {
	var mu sync.Mutex
	var queries []string
	pool := testutil.SharedTestDBWithQueryObserver(t, func(sql string) {
		mu.Lock()
		queries = append(queries, sql)
		mu.Unlock()
	})
	ctx := context.Background()

	insertsFor := func(table string) []string {
		mu.Lock()
		defer mu.Unlock()
		var out []string
		for _, q := range queries {
			if strings.Contains(q, "INSERT INTO "+table) {
				out = append(out, q)
			}
		}
		return out
	}
	resetQueries := func() {
		mu.Lock()
		queries = nil
		mu.Unlock()
	}
	register := func(t *testing.T, table string, declareTimestamps bool) *registry.Registry {
		t.Helper()
		fields := map[string]*registry.Field{
			"id":   registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
			"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		}
		if declareTimestamps {
			fields["create_date"] = registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil)
			fields["write_date"] = registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil)
		}
		reg := registry.NewRegistry()
		if err := reg.Register(registry.NewModel("test."+table, table, "ORM-002a audit gate", "", fields)); err != nil {
			t.Fatalf("register test.%s: %v", table, err)
		}
		return reg
	}
	mustCreateTable := func(t *testing.T, table, ddl string) {
		t.Helper()
		if _, err := pool.Exec(ctx, ddl); err != nil {
			t.Fatalf("create table %s: %v", table, err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", table))
		})
	}
	onlyInsert := func(t *testing.T, table string) string {
		t.Helper()
		ins := insertsFor(table)
		if len(ins) != 1 {
			t.Fatalf("INSERT statements for %s = %d, want 1: %v", table, len(ins), ins)
		}
		return strings.ToUpper(ins[0])
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	t.Run("create_omits_both_when_not_declared_and_columns_absent", func(t *testing.T) {
		table := "orm002a_a_" + suffix
		reg := register(t, table, false)
		mustCreateTable(t, table, fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY, name VARCHAR(255) NOT NULL)", table))
		resetQueries()
		id, err := Create(ctx, pool, reg, nil, nil, "test."+table, table, map[string]interface{}{"name": "a"})
		if err != nil {
			t.Fatalf("Create on a model without create_date/write_date failed, so the columns were forced into the INSERT: %v", err)
		}
		if id <= 0 {
			t.Fatalf("Create returned id %d", id)
		}
		sql := onlyInsert(t, table)
		if strings.Contains(sql, "CREATE_DATE") || strings.Contains(sql, "WRITE_DATE") {
			t.Errorf("INSERT forced an undeclared timestamp into the statement: %s", sql)
		}
	})

	t.Run("create_omits_both_when_not_declared_even_if_columns_present", func(t *testing.T) {
		table := "orm002a_b_" + suffix
		reg := register(t, table, false)
		mustCreateTable(t, table, fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY, name VARCHAR(255) NOT NULL, create_date TIMESTAMP, write_date TIMESTAMP)", table))
		resetQueries()
		id, err := Create(ctx, pool, reg, nil, nil, "test."+table, table, map[string]interface{}{"name": "b"})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		sql := onlyInsert(t, table)
		if strings.Contains(sql, "CREATE_DATE") || strings.Contains(sql, "WRITE_DATE") {
			t.Errorf("INSERT forced an undeclared timestamp into the statement: %s", sql)
		}
		var bothNull bool
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT create_date IS NULL AND write_date IS NULL FROM %s WHERE id = $1", table), id).Scan(&bothNull); err != nil {
			t.Fatalf("read stamps: %v", err)
		}
		if !bothNull {
			t.Error("undeclared create_date/write_date were written to a table that carries the columns")
		}
	})

	t.Run("create_stamps_both_when_declared", func(t *testing.T) {
		table := "orm002a_c_" + suffix
		reg := register(t, table, true)
		mustCreateTable(t, table, fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY, name VARCHAR(255) NOT NULL, create_date TIMESTAMP, write_date TIMESTAMP)", table))
		resetQueries()
		id, err := Create(ctx, pool, reg, nil, nil, "test."+table, table, map[string]interface{}{"name": "c"})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		sql := onlyInsert(t, table)
		if !strings.Contains(sql, "CREATE_DATE") || !strings.Contains(sql, "WRITE_DATE") {
			t.Errorf("INSERT dropped a declared timestamp from the statement: %s", sql)
		}
		var bothSet bool
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT create_date IS NOT NULL AND write_date IS NOT NULL FROM %s WHERE id = $1", table), id).Scan(&bothSet); err != nil {
			t.Fatalf("read stamps: %v", err)
		}
		if !bothSet {
			t.Error("declared create_date/write_date were not stamped")
		}
	})

	t.Run("createbatch_omits_both_when_not_declared", func(t *testing.T) {
		table := "orm002a_d_" + suffix
		reg := register(t, table, false)
		mustCreateTable(t, table, fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY, name VARCHAR(255) NOT NULL)", table))
		resetQueries()
		ids, err := CreateBatch(ctx, pool, reg, nil, nil, "test."+table, table, []map[string]interface{}{{"name": "d1"}, {"name": "d2"}})
		if err != nil {
			t.Fatalf("CreateBatch on a model without create_date/write_date failed, so the columns were forced into the INSERT: %v", err)
		}
		if len(ids) != 2 {
			t.Fatalf("CreateBatch returned %d ids, want 2", len(ids))
		}
		sql := onlyInsert(t, table)
		if strings.Contains(sql, "CREATE_DATE") || strings.Contains(sql, "WRITE_DATE") {
			t.Errorf("batch INSERT forced an undeclared timestamp into the statement: %s", sql)
		}
	})

	t.Run("createbatch_stamps_both_when_declared", func(t *testing.T) {
		table := "orm002a_e_" + suffix
		reg := register(t, table, true)
		mustCreateTable(t, table, fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY, name VARCHAR(255) NOT NULL, create_date TIMESTAMP, write_date TIMESTAMP)", table))
		resetQueries()
		ids, err := CreateBatch(ctx, pool, reg, nil, nil, "test."+table, table, []map[string]interface{}{{"name": "e1"}, {"name": "e2"}})
		if err != nil {
			t.Fatalf("CreateBatch: %v", err)
		}
		if len(ids) != 2 {
			t.Fatalf("CreateBatch returned %d ids, want 2", len(ids))
		}
		sql := onlyInsert(t, table)
		if !strings.Contains(sql, "CREATE_DATE") || !strings.Contains(sql, "WRITE_DATE") {
			t.Errorf("batch INSERT dropped a declared timestamp from the statement: %s", sql)
		}
		var stamped int
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s WHERE create_date IS NOT NULL AND write_date IS NOT NULL", table)).Scan(&stamped); err != nil {
			t.Fatalf("read stamps: %v", err)
		}
		if stamped != 2 {
			t.Errorf("%d of 2 batch rows carry both timestamps", stamped)
		}
	})

	// registerRelationalOnly models stock.backorder.confirmation: its only
	// declared field is pick_ids, a many2many stored in a junction table, and
	// it declares neither audit timestamp. After the many2many value is split
	// out for the post-INSERT handler and the timestamp gate drops the audit
	// columns, no column-backed value remains. The INSERT must fall back to
	// the table defaults rather than emit the column-less statement
	// `INSERT INTO <table> () VALUES ()`, which is a SQL syntax error.
	registerRelationalOnly := func(t *testing.T, table string) *registry.Registry {
		t.Helper()
		fields := map[string]*registry.Field{
			"id":       registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
			"pick_ids": registry.NewField("pick_ids", "many2many", "Transfers", false, false, true, "stock.picking", "", "", "", nil),
		}
		reg := registry.NewRegistry()
		if err := reg.Register(registry.NewModel("test."+table, table, "ORM-002b column-less gate", "", fields)); err != nil {
			t.Fatalf("register test.%s: %v", table, err)
		}
		return reg
	}

	t.Run("create_uses_default_values_when_no_column_backed_value_remains", func(t *testing.T) {
		table := "orm002b_f_" + suffix
		reg := registerRelationalOnly(t, table)
		mustCreateTable(t, table, fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY, create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP, write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP)", table))
		resetQueries()
		// A wizard's pick_ids value is relational, not column-backed, so after
		// it is split out for the post-INSERT handler no column-backed value
		// remains and the INSERT carries no columns at all.
		id, err := Create(ctx, pool, reg, nil, nil, "test."+table, table, map[string]interface{}{})
		if err != nil {
			t.Fatalf("Create on a relational-only model emitted a column-less INSERT: %v", err)
		}
		if id <= 0 {
			t.Fatalf("Create returned id %d, so the caller cannot write the relation rows afterwards", id)
		}
		sql := onlyInsert(t, table)
		if strings.Contains(sql, "()") {
			t.Errorf("INSERT for a relational-only model kept a column-less column list: %s", sql)
		}
		if !strings.Contains(sql, "DEFAULT VALUES") {
			t.Errorf("INSERT for a relational-only model = %s, want DEFAULT VALUES", sql)
		}
		var stamped bool
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT create_date IS NOT NULL AND write_date IS NOT NULL FROM %s WHERE id = $1", table), id).Scan(&stamped); err != nil {
			t.Fatalf("read stamps: %v", err)
		}
		if !stamped {
			t.Error("the row did not take the table's default audit timestamps")
		}
	})

	t.Run("createbatch_uses_default_values_when_no_column_backed_value_remains", func(t *testing.T) {
		table := "orm002b_g_" + suffix
		reg := registerRelationalOnly(t, table)
		mustCreateTable(t, table, fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY, create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP, write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP)", table))
		resetQueries()
		ids, err := CreateBatch(ctx, pool, reg, nil, nil, "test."+table, table, []map[string]interface{}{{}, {}})
		if err != nil {
			t.Fatalf("CreateBatch on a relational-only model emitted a column-less INSERT: %v", err)
		}
		if len(ids) != 2 || ids[0] <= 0 || ids[1] <= 0 {
			t.Fatalf("CreateBatch returned ids %v, want two positive ids", ids)
		}
		ins := insertsFor(table)
		if len(ins) != 2 {
			t.Fatalf("INSERT statements for %s = %d, want 2: %v", table, len(ins), ins)
		}
		for _, q := range ins {
			sql := strings.ToUpper(q)
			if !strings.Contains(sql, "DEFAULT VALUES") {
				t.Errorf("batch INSERT for a relational-only model = %s, want DEFAULT VALUES", sql)
			}
		}
	})
}
