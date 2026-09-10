package config

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
)

// setupTestDB creates a test database connection for config tests
func setupTestDB(t *testing.T) *db.Pool {
	t.Helper()

	ctx := context.Background()

	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		host = "localhost"
	}

	port := 5433
	if portStr := os.Getenv("TEST_DB_PORT"); portStr != "" {
		fmt.Sscanf(portStr, "%d", &port)
	}

	user := os.Getenv("TEST_DB_USER")
	if user == "" {
		user = "godo"
	}

	password := os.Getenv("TEST_DB_PASSWORD")
	if password == "" {
		password = "godo"
	}

	dbName := os.Getenv("TEST_DB_NAME")
	if dbName == "" {
		dbName = "godo_test"
	}

	config := &db.Config{
		Host:            host,
		Port:            port,
		User:            user,
		Password:        password,
		Name:            dbName,
		SSLMode:         "disable",
		MaxConnections:  10,
		MaxIdleConns:    5,
		ConnMaxLifetime: 5 * time.Minute,
	}

	pool, err := db.NewPool(ctx, config)
	if err != nil {
		if os.Getenv("TEST_DB_REQUIRED") == "true" {
			t.Fatalf("Required test database is unavailable: %v", err)
		}
		t.Skipf("Skipping PostgreSQL-backed test: %v (set TEST_DB_REQUIRED=true to require it)", err)
	}

	// Ensure table exists
	_, _ = pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS ir_config_parameter (
			id SERIAL PRIMARY KEY,
			key VARCHAR(255) UNIQUE NOT NULL,
			value TEXT NOT NULL,
			create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			active BOOLEAN DEFAULT TRUE
		)
	`)

	return pool
}

func cleanupTestDB(t *testing.T, pool *db.Pool) {
	t.Helper()
	if pool != nil {
		pool.Close()
	}
}

func TestParameterService_SetAndGetParam(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	// Test SetParam
	err := svc.SetParam(ctx, "test.key", "test_value")
	if err != nil {
		t.Fatalf("SetParam failed: %v", err)
	}

	// Test GetParam
	value, err := svc.GetParam(ctx, "test.key")
	if err != nil {
		t.Fatalf("GetParam failed: %v", err)
	}
	if value != "test_value" {
		t.Errorf("expected 'test_value', got '%s'", value)
	}

	// Test update existing param
	err = svc.SetParam(ctx, "test.key", "updated_value")
	if err != nil {
		t.Fatalf("SetParam update failed: %v", err)
	}

	value, err = svc.GetParam(ctx, "test.key")
	if err != nil {
		t.Fatalf("GetParam after update failed: %v", err)
	}
	if value != "updated_value" {
		t.Errorf("expected 'updated_value', got '%s'", value)
	}
}

func TestParameterService_GetParamNotFound(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	_, err := svc.GetParam(ctx, "nonexistent.key.unique123")
	if err == nil {
		t.Error("expected error for nonexistent key, got nil")
	}
}

func TestParameterService_GetParamDefault(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	// Test with nonexistent key - should return default
	value := svc.GetParamDefault(ctx, "nonexistent.key.default", "default_value")
	if value != "default_value" {
		t.Errorf("expected 'default_value', got '%s'", value)
	}

	// Set a value and test
	err := svc.SetParam(ctx, "existing.key", "real_value")
	if err != nil {
		t.Fatalf("SetParam failed: %v", err)
	}

	value = svc.GetParamDefault(ctx, "existing.key", "default_value")
	if value != "real_value" {
		t.Errorf("expected 'real_value', got '%s'", value)
	}
}

func TestParameterService_GetParamBool(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	tests := []struct {
		name         string
		key          string
		setValue     string
		defaultValue bool
		expected     bool
	}{
		{"true lowercase", "bool.true", "true", false, true},
		{"True mixed", "bool.True", "True", false, true},
		{"TRUE uppercase", "bool.TRUE", "TRUE", false, true},
		{"1", "bool.one", "1", false, true},
		{"yes", "bool.yes", "yes", false, true},
		{"Yes mixed", "bool.Yes", "Yes", false, true},
		{"YES uppercase", "bool.YES", "YES", false, true},
		{"false lowercase", "bool.false", "false", true, false},
		{"False mixed", "bool.False", "False", true, false},
		{"FALSE uppercase", "bool.FALSE", "FALSE", true, false},
		{"0", "bool.zero", "0", true, false},
		{"no", "bool.no", "no", true, false},
		{"No mixed", "bool.No", "No", true, false},
		{"NO uppercase", "bool.NO", "NO", true, false},
		{"empty string", "bool.empty", "", true, false},
		{"invalid returns default true", "bool.invalid", "notabool", true, true},
		{"invalid returns default false", "bool.invalid2", "xyz", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.SetParam(ctx, tt.key, tt.setValue)
			if err != nil {
				t.Fatalf("SetParam failed: %v", err)
			}
			svc.ClearCache() // Clear cache to ensure fresh read

			result := svc.GetParamBool(ctx, tt.key, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}

	// Test nonexistent key returns default
	result := svc.GetParamBool(ctx, "nonexistent.bool.unique", true)
	if result != true {
		t.Error("expected true for nonexistent key with default true")
	}

	result = svc.GetParamBool(ctx, "nonexistent.bool2.unique", false)
	if result != false {
		t.Error("expected false for nonexistent key with default false")
	}
}

func TestParameterService_GetParamInt(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	tests := []struct {
		name         string
		key          string
		setValue     string
		defaultValue int
		expected     int
	}{
		{"positive integer", "int.positive", "42", 0, 42},
		{"zero", "int.zero", "0", 10, 0},
		{"negative integer", "int.negative", "-5", 0, -5},
		{"large integer", "int.large", "1000000", 0, 1000000},
		{"invalid returns default", "int.invalid", "not_a_number", 99, 99},
		{"float returns default", "int.float", "3.14", 99, 99},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.SetParam(ctx, tt.key, tt.setValue)
			if err != nil {
				t.Fatalf("SetParam failed: %v", err)
			}
			svc.ClearCache()

			result := svc.GetParamInt(ctx, tt.key, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}

	// Test nonexistent key returns default
	result := svc.GetParamInt(ctx, "nonexistent.int.unique", 123)
	if result != 123 {
		t.Errorf("expected 123 for nonexistent key, got %d", result)
	}
}

func TestParameterService_GetParamFloat(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	tests := []struct {
		name         string
		key          string
		setValue     string
		defaultValue float64
		expected     float64
	}{
		{"positive float", "float.positive", "3.14159", 0, 3.14159},
		{"integer as float", "float.integer", "42", 0, 42.0},
		{"zero", "float.zero", "0", 1.5, 0},
		{"negative float", "float.negative", "-2.5", 0, -2.5},
		{"scientific notation", "float.scientific", "1.5e10", 0, 1.5e10},
		{"invalid returns default", "float.invalid", "not_a_float", 9.9, 9.9},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.SetParam(ctx, tt.key, tt.setValue)
			if err != nil {
				t.Fatalf("SetParam failed: %v", err)
			}
			svc.ClearCache()

			result := svc.GetParamFloat(ctx, tt.key, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("expected %f, got %f", tt.expected, result)
			}
		})
	}

	// Test nonexistent key returns default
	result := svc.GetParamFloat(ctx, "nonexistent.float.unique", 1.23)
	if result != 1.23 {
		t.Errorf("expected 1.23 for nonexistent key, got %f", result)
	}
}

func TestParameterService_DeleteParam(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	// Create a param
	err := svc.SetParam(ctx, "delete.test", "value")
	if err != nil {
		t.Fatalf("SetParam failed: %v", err)
	}

	// Verify it exists
	_, err = svc.GetParam(ctx, "delete.test")
	if err != nil {
		t.Fatalf("GetParam failed: %v", err)
	}

	// Delete it
	err = svc.DeleteParam(ctx, "delete.test")
	if err != nil {
		t.Fatalf("DeleteParam failed: %v", err)
	}

	// Verify it's gone
	svc.ClearCache()
	_, err = svc.GetParam(ctx, "delete.test")
	if err == nil {
		t.Error("expected error for deleted param, got nil")
	}
}

func TestParameterService_DeleteParamNotFound(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	err := svc.DeleteParam(ctx, "nonexistent.key.delete")
	if err == nil {
		t.Error("expected error for nonexistent key, got nil")
	}
}

func TestParameterService_GetAllParams(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	// Set multiple params with unique prefix
	prefix := fmt.Sprintf("all_%d", time.Now().UnixNano())
	params := map[string]string{
		prefix + ".param1": "value1",
		prefix + ".param2": "value2",
		prefix + ".param3": "value3",
	}

	for k, v := range params {
		if err := svc.SetParam(ctx, k, v); err != nil {
			t.Fatalf("SetParam failed: %v", err)
		}
	}

	// Get all params
	result, err := svc.GetAllParams(ctx)
	if err != nil {
		t.Fatalf("GetAllParams failed: %v", err)
	}

	// Verify all params are present
	for k, v := range params {
		if result[k] != v {
			t.Errorf("expected %s=%s, got %s=%s", k, v, k, result[k])
		}
	}
}

func TestParameterService_ClearCache(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	// Set a param and read it (populates cache)
	err := svc.SetParam(ctx, "cache.test", "original")
	if err != nil {
		t.Fatalf("SetParam failed: %v", err)
	}

	_, err = svc.GetParam(ctx, "cache.test")
	if err != nil {
		t.Fatalf("GetParam failed: %v", err)
	}

	// Update directly in DB (bypassing cache)
	_, err = pool.Exec(ctx, "UPDATE ir_config_parameter SET value = 'modified' WHERE key = 'cache.test'")
	if err != nil {
		t.Fatalf("Direct update failed: %v", err)
	}

	// Should still return cached value
	value, err := svc.GetParam(ctx, "cache.test")
	if err != nil {
		t.Fatalf("GetParam failed: %v", err)
	}
	if value != "original" {
		t.Errorf("expected cached 'original', got '%s'", value)
	}

	// Clear cache
	svc.ClearCache()

	// Now should return updated value
	value, err = svc.GetParam(ctx, "cache.test")
	if err != nil {
		t.Fatalf("GetParam after cache clear failed: %v", err)
	}
	if value != "modified" {
		t.Errorf("expected 'modified' after cache clear, got '%s'", value)
	}
}

func TestParameterService_CacheExpiry(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()

	// Create service with short TTL for testing
	svc := &ParameterService{
		dbPool: pool,
		cache:  make(map[string]cachedParam),
		ttl:    50 * time.Millisecond, // Very short TTL
	}

	// Set and read a param
	err := svc.SetParam(ctx, "expiry.test", "value")
	if err != nil {
		t.Fatalf("SetParam failed: %v", err)
	}

	value, err := svc.GetParam(ctx, "expiry.test")
	if err != nil {
		t.Fatalf("GetParam failed: %v", err)
	}
	if value != "value" {
		t.Errorf("expected 'value', got '%s'", value)
	}

	// Update directly in DB
	_, err = pool.Exec(ctx, "UPDATE ir_config_parameter SET value = 'expired_value' WHERE key = 'expiry.test'")
	if err != nil {
		t.Fatalf("Direct update failed: %v", err)
	}

	// Wait for cache to expire
	time.Sleep(100 * time.Millisecond)

	// Should now return new value from DB
	value, err = svc.GetParam(ctx, "expiry.test")
	if err != nil {
		t.Fatalf("GetParam after expiry failed: %v", err)
	}
	if value != "expired_value" {
		t.Errorf("expected 'expired_value' after cache expiry, got '%s'", value)
	}
}

func TestGlobalParameterService(t *testing.T) {
	// Reset global service
	globalParamService = nil

	// Test GetParameterService panics when not initialized
	defer func() {
		if r := recover(); r == nil {
			t.Error("expected GetParameterService to panic when not initialized")
		}
	}()
	GetParameterService()
}

func TestGetParameterServiceOrNil(t *testing.T) {
	// Reset global service
	globalParamService = nil

	svc := GetParameterServiceOrNil()
	if svc != nil {
		t.Error("expected nil when not initialized")
	}
}

func TestInitParameterService(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	// Reset global service
	globalParamService = nil

	// Initialize
	InitParameterService(pool)

	// Should not panic now
	svc := GetParameterService()
	if svc == nil {
		t.Error("expected non-nil service after initialization")
	}

	// GetParameterServiceOrNil should also work
	svc = GetParameterServiceOrNil()
	if svc == nil {
		t.Error("expected non-nil service from GetParameterServiceOrNil")
	}
}

func TestParameterService_ConcurrentAccess(t *testing.T) {
	pool := setupTestDB(t)
	defer cleanupTestDB(t, pool)

	ctx := context.Background()
	svc := NewParameterService(pool)

	// Set initial param
	err := svc.SetParam(ctx, "concurrent.test", "initial")
	if err != nil {
		t.Fatalf("SetParam failed: %v", err)
	}

	// Run concurrent reads and writes
	done := make(chan bool, 20)

	// Concurrent readers
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				_, _ = svc.GetParam(ctx, "concurrent.test")
			}
			done <- true
		}()
	}

	// Concurrent writers
	for i := 0; i < 10; i++ {
		go func(id int) {
			for j := 0; j < 10; j++ {
				_ = svc.SetParam(ctx, "concurrent.test", "value")
			}
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < 20; i++ {
		<-done
	}

	// Should complete without deadlock or panic
}
