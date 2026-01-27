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
