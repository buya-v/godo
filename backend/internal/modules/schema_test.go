package modules

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"godo/internal/testutil"
)

// schemaTestCounter provides unique identifiers for test isolation
var schemaTestCounter int64

// uniqueModuleName generates a unique module name for test isolation
func uniqueModuleName(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&schemaTestCounter, 1))
}

func TestSchemaManager_CreateSchema(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a temporary module directory with migrations
	tempDir, err := os.MkdirTemp("", "godo_schema_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, "test_module")
	if err := os.MkdirAll(modulePath, 0755); err != nil {
		t.Fatalf("Failed to create module dir: %v", err)
	}

	migrationsPath := filepath.Join(modulePath, "migrations")
	if err := os.MkdirAll(migrationsPath, 0755); err != nil {
		t.Fatalf("Failed to create migrations dir: %v", err)
	}

	// Create a test migration file
	migrationSQL := `
		CREATE TABLE IF NOT EXISTS test_module_table (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		);
	`
	migrationFile := filepath.Join(migrationsPath, "000001_create_test_table.up.sql")
	if err := os.WriteFile(migrationFile, []byte(migrationSQL), 0644); err != nil {
		t.Fatalf("Failed to write migration file: %v", err)
	}

	// Create module
	module := &Module{
		Name: "test_module",
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
		},
		State: "uninstalled",
	}

	// Create schema manager and apply migrations
	schemaManager := NewSchemaManager(pool)
	if err := schemaManager.CreateSchema(ctx, module); err != nil {
		t.Fatalf("Failed to create schema: %v", err)
	}

	// Verify table was created
	var exists bool
	err = pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT FROM information_schema.tables 
			WHERE table_schema = 'public' 
			AND table_name = 'test_module_table'
		)
	`).Scan(&exists)
	if err != nil {
		t.Fatalf("Failed to check table existence: %v", err)
	}
	if !exists {
		t.Error("Table test_module_table was not created")
	}

	// Verify migration was recorded
	var count int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) 
		FROM ir_module_migration 
		WHERE module_name = $1 AND migration_name = $2
	`, "test_module", "000001_create_test_table.up.sql").Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check migration record: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 migration record, got %d", count)
	}
}

func TestSchemaManager_CreateSchema_NoMigrations(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	tempDir, err := os.MkdirTemp("", "godo_schema_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, "test_module")
	if err := os.MkdirAll(modulePath, 0755); err != nil {
		t.Fatalf("Failed to create module dir: %v", err)
	}

	module := &Module{
		Name: "test_module",
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
		},
		State: "uninstalled",
	}

	schemaManager := NewSchemaManager(pool)
	// Should not error if no migrations directory exists
	if err := schemaManager.CreateSchema(ctx, module); err != nil {
		t.Fatalf("Failed to create schema (no migrations): %v", err)
	}
}

func TestSchemaManager_CreateSchema_MultipleMigrations(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	tempDir, err := os.MkdirTemp("", "godo_schema_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	moduleName := uniqueModuleName("test_module")
	modulePath := filepath.Join(tempDir, moduleName)
	migrationsPath := filepath.Join(modulePath, "migrations")
	if err := os.MkdirAll(migrationsPath, 0755); err != nil {
		t.Fatalf("Failed to create migrations dir: %v", err)
	}

	// Create multiple migrations with unique table names
	tableName1 := fmt.Sprintf("test_table1_%d", time.Now().UnixNano())
	tableName2 := fmt.Sprintf("test_table2_%d", time.Now().UnixNano())

	migration1 := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %s (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255)
		);
	`, tableName1)
	if err := os.WriteFile(filepath.Join(migrationsPath, "000001_create_table1.up.sql"), []byte(migration1), 0644); err != nil {
		t.Fatalf("Failed to write migration 1: %v", err)
	}

	migration2 := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %s (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255)
		);
	`, tableName2)
	if err := os.WriteFile(filepath.Join(migrationsPath, "000002_create_table2.up.sql"), []byte(migration2), 0644); err != nil {
		t.Fatalf("Failed to write migration 2: %v", err)
	}

	module := &Module{
		Name: moduleName,
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
		},
		State: "uninstalled",
	}

	schemaManager := NewSchemaManager(pool)
	if err := schemaManager.CreateSchema(ctx, module); err != nil {
		t.Fatalf("Failed to create schema: %v", err)
	}

	// Verify both tables were created
	var count int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM information_schema.tables
		WHERE table_schema = 'public'
		AND table_name IN ($1, $2)
	`, tableName1, tableName2).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check tables: %v", err)
	}
	if count != 2 {
		t.Errorf("Expected 2 tables, got %d", count)
	}

	// Verify both migrations were recorded
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM ir_module_migration
		WHERE module_name = $1
	`, moduleName).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check migrations: %v", err)
	}
	if count != 2 {
		t.Errorf("Expected 2 migration records, got %d", count)
	}
}

func TestSchemaManager_CreateSchema_AlreadyApplied(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	tempDir, err := os.MkdirTemp("", "godo_schema_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, "test_module")
	migrationsPath := filepath.Join(modulePath, "migrations")
	if err := os.MkdirAll(migrationsPath, 0755); err != nil {
		t.Fatalf("Failed to create migrations dir: %v", err)
	}

	migrationSQL := `
		CREATE TABLE IF NOT EXISTS test_table (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255)
		);
	`
	migrationFile := filepath.Join(migrationsPath, "000001_create_table.up.sql")
	if err := os.WriteFile(migrationFile, []byte(migrationSQL), 0644); err != nil {
		t.Fatalf("Failed to write migration file: %v", err)
	}

	module := &Module{
		Name: "test_module",
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0",
		},
		State: "uninstalled",
	}

	schemaManager := NewSchemaManager(pool)

	// Apply first time
	if err := schemaManager.CreateSchema(ctx, module); err != nil {
		t.Fatalf("Failed to create schema (first time): %v", err)
	}

	// Apply second time - should skip already applied migrations
	if err := schemaManager.CreateSchema(ctx, module); err != nil {
		t.Fatalf("Failed to create schema (second time): %v", err)
	}

	// Verify migration was only recorded once
	var count int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) 
		FROM ir_module_migration 
		WHERE module_name = $1 AND migration_name = $2
	`, "test_module", "000001_create_table.up.sql").Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check migration record: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 migration record, got %d", count)
	}
}
