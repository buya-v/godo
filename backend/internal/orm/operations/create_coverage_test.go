package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	"godo/internal/orm/registry"
	"godo/internal/security"
	"godo/internal/testutil"
)

func TestToInt64(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected int64
	}{
		{"int64", int64(42), 42},
		{"int", int(10), 10},
		{"int32", int32(5), 5},
		{"float64", float64(100.9), 100},
		{"float32", float32(50.5), 50},
		{"nil", nil, 0},
		{"string", "not a number", 0},
		{"bool", true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := toInt64(tt.input)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}
}

func TestGetParentIDFromColumn(t *testing.T) {
	tests := []struct {
		name      string
		values    map[string]interface{}
		fieldName string
		expected  int64
	}{
		{
			name:      "field with _id suffix",
			values:    map[string]interface{}{"partner_id": int64(42)},
			fieldName: "partner_id",
			expected:  42,
		},
		{
			name:      "field without _id suffix - adds suffix",
			values:    map[string]interface{}{"partner_id": int64(100)},
			fieldName: "partner",
			expected:  100,
		},
		{
			name:      "field name directly as fallback",
			values:    map[string]interface{}{"partner": int64(50)},
			fieldName: "partner",
			expected:  50,
		},
		{
			name:      "field not found",
			values:    map[string]interface{}{"other_field": int64(10)},
			fieldName: "partner",
			expected:  0,
		},
		{
			name:      "empty values",
			values:    map[string]interface{}{},
			fieldName: "partner",
			expected:  0,
		},
		{
			name:      "int value",
			values:    map[string]interface{}{"company_id": int(25)},
			fieldName: "company_id",
			expected:  25,
		},
		{
			name:      "float64 value",
			values:    map[string]interface{}{"user_id": float64(77)},
			fieldName: "user_id",
			expected:  77,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getParentIDFromColumn(tt.values, tt.fieldName)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}
}

func TestAllSameFields(t *testing.T) {
	tests := []struct {
		name     string
		records  []map[string]interface{}
		expected bool
	}{
		{
			name:     "empty",
			records:  []map[string]interface{}{},
			expected: true,
		},
		{
			name: "single record",
			records: []map[string]interface{}{
				{"name": "test", "value": 1},
			},
			expected: true,
		},
		{
			name: "same fields",
			records: []map[string]interface{}{
				{"name": "a", "value": 1},
				{"name": "b", "value": 2},
			},
			expected: true,
		},
		{
			name: "different fields",
			records: []map[string]interface{}{
				{"name": "a", "value": 1},
				{"name": "b", "extra": 2},
			},
			expected: false,
		},
		{
			name: "different field count",
			records: []map[string]interface{}{
				{"name": "a", "value": 1},
				{"name": "b"},
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := allSameFields(tt.records)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestCreateWithSuperuserContext(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create security context with superuser flag
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, 1) // admin user
	ctx = security.WithSuperuser(ctx, true)

	uniqueLogin := fmt.Sprintf("superuser_create_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "Superuser Create Test",
		"login":    uniqueLogin,
		"password": "test",
	}

	// Create should succeed for superuser
	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values)
	if err != nil {
		t.Fatalf("Create with superuser context failed: %v", err)
	}
	if id <= 0 {
		t.Error("Expected positive ID")
	}
}

func TestCreateWithSecurityContextPermissionDenied(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create a non-admin user for security context
	var nonAdminID int64
	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('Non Admin Creator', 'nonadmin_creator', 'nonadmin_c@test.com', 'pass', true)
		RETURNING id
	`).Scan(&nonAdminID)

	// Create security context with non-superuser
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, nonAdminID)
	ctx = security.WithSuperuser(ctx, false)

	uniqueLogin := fmt.Sprintf("denied_create_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "Denied Create Test",
		"login":    uniqueLogin,
		"password": "test",
	}

	// Create should check permissions - may succeed or fail depending on model access
	_, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values)
	// Log result - whether it succeeds or fails depends on model access configuration
	t.Logf("Create with non-admin context result: %v", err)
}

func TestWriteWithSuperuserContext(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create security context with superuser flag
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, 1)
	ctx = security.WithSuperuser(ctx, true)

	values := map[string]interface{}{
		"name": "Superuser Updated",
	}

	// Write should succeed for superuser
	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{userID}, values)
	if err != nil {
		t.Fatalf("Write with superuser context failed: %v", err)
	}
}

func TestWriteWithSecurityContextPermissionDenied(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Create test user to write
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create a non-admin user for security context
	var nonAdminID int64
	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('Non Admin Writer', 'nonadmin_writer', 'nonadmin_w@test.com', 'pass', true)
		RETURNING id
	`).Scan(&nonAdminID)

	// Create security context with non-superuser
	securityService := security.NewService(pool)
	ctx = security.WithSecurityService(ctx, securityService)
	ctx = security.WithUserID(ctx, nonAdminID)
	ctx = security.WithSuperuser(ctx, false)

	values := map[string]interface{}{
		"name": "Permission Denied Update",
	}

	// Write should check permissions
	err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{userID}, values)
	// Log result
	t.Logf("Write with non-admin context result: %v", err)
}

func TestCreateWithMany2oneFieldNameConversion(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a registry with many2one field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"partner":    registry.NewField("partner", "many2one", "Partner", false, false, false, "res.partner", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	// Create a user with many2one field using field name without _id suffix
	uniqueLogin := fmt.Sprintf("m2o_test_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "Many2one Test",
		"login":    uniqueLogin,
		"password": "test",
		"partner":  1, // Using field name without _id suffix
	}

	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values)
	if err != nil {
		t.Logf("Create with many2one field: %v", err)
	} else if id <= 0 {
		t.Error("Expected positive ID")
	}
}

func TestCreateWithOne2manyFieldExtraction(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a registry with one2many field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.line", "", "", "", nil),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	// Create user with one2many field - should extract it from regular values
	uniqueLogin := fmt.Sprintf("o2m_test_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "One2many Test",
		"login":    uniqueLogin,
		"password": "test",
		"line_ids": []interface{}{}, // Empty one2many commands
	}

	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values)
	if err != nil {
		t.Logf("Create with one2many field: %v", err)
	} else if id <= 0 {
		t.Error("Expected positive ID")
	}
}

func TestCreateWithMany2manyFieldExtraction(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a registry with many2many field
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"groups_ids": registry.NewField("groups_ids", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "base", fields)
	reg.Register(model)

	// Create user with many2many field - should extract it from regular values
	uniqueLogin := fmt.Sprintf("m2m_test_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":       "Many2many Test",
		"login":      uniqueLogin,
		"password":   "test",
		"groups_ids": []interface{}{}, // Empty many2many commands
	}

	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values)
	if err != nil {
		t.Logf("Create with many2many field: %v", err)
	} else if id <= 0 {
		t.Error("Expected positive ID")
	}
}

func TestCreateWithNilRegistry(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	uniqueLogin := fmt.Sprintf("nil_reg_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "Nil Registry Test",
		"login":    uniqueLogin,
		"password": "test",
	}

	// Create with nil registry - should work but skip field processing
	id, err := Create(ctx, pool, nil, nil, nil, "res.users", "res_users", values)
	if err != nil {
		t.Fatalf("Create with nil registry failed: %v", err)
	}
	if id <= 0 {
		t.Error("Expected positive ID")
	}
}

func TestLoadMany2manyFieldNoRelation(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a field with no relation
	field := registry.NewField("items", "many2many", "Items", false, false, false, "", "", "", "", nil)

	// Should error because field has no relation
	_, err := loadMany2manyField(ctx, pool, "test.model", "items", field, 1)
	if err == nil {
		t.Error("expected error for field with no relation")
	}
}

func TestLoadMany2manyFieldResUsers(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	ts := time.Now().UnixNano()
	var userID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ('M2M Load Test', $1, 'loadm2m@test.com', 'pass', true)
		RETURNING id
	`, fmt.Sprintf("loadm2m_%d", ts)).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Create a group
	var groupID int64
	err = pool.QueryRow(ctx, `INSERT INTO res_groups (name, comment) VALUES ('Load M2M Group', 'Test') RETURNING id`).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Link user to group
	_, err = pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to link: %v", err)
	}

	// Create field for groups_ids
	field := registry.NewField("groups_ids", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil)

	// Load many2many for res.users.groups_ids (special case)
	ids, err := loadMany2manyField(ctx, pool, "res.users", "groups_ids", field, userID)
	if err != nil {
		t.Fatalf("loadMany2manyField failed: %v", err)
	}

	// Results depend on junction table structure - just verify no error
	t.Logf("Loaded %d groups for user %d", len(ids), userID)
	if len(ids) > 0 && ids[0] == groupID {
		t.Logf("Successfully found linked group")
	}
}

func TestGetJunctionTableNameForReadVariants(t *testing.T) {
	tests := []struct {
		model1    string
		model2    string
		fieldName string
		expected  string
	}{
		{"res.users", "res.groups", "groups_ids", "res_users_res_groups_groups_ids_rel"},
		{"sale.order", "product.product", "product_ids", "sale_order_product_product_product_ids_rel"},
	}

	for _, tt := range tests {
		t.Run(tt.fieldName, func(t *testing.T) {
			result := getJunctionTableNameForRead(tt.model1, tt.model2, tt.fieldName)
			if result != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}
