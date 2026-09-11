package modules

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/buya-v/godo/internal/db"

	"github.com/jackc/pgx/v5"
)

// SchemaManager handles module schema creation and updates
type SchemaManager struct {
	dbPool db.Querier
}

// NewSchemaManager creates a new schema manager
func NewSchemaManager(dbPool db.Querier) *SchemaManager {
	return &SchemaManager{
		dbPool: dbPool,
	}
}

// CreateSchema creates or updates the database schema for a module
func (sm *SchemaManager) CreateSchema(ctx context.Context, module *Module) error {
	migrationsPath := filepath.Join(module.Path, "migrations")

	// Check if migrations directory exists
	if _, err := os.Stat(migrationsPath); os.IsNotExist(err) {
		// No migrations directory - module doesn't define schema changes
		return nil
	}

	// Find all migration files
	migrations, err := sm.findMigrations(migrationsPath)
	if err != nil {
		return fmt.Errorf("failed to find migrations: %w", err)
	}

	if len(migrations) == 0 {
		return nil // No migrations to apply
	}

	// Check which migrations have already been applied
	appliedMigrations, err := sm.getAppliedMigrations(ctx, module.Name)
	if err != nil {
		return fmt.Errorf("failed to get applied migrations: %w", err)
	}

	// Apply pending migrations
	for _, migration := range migrations {
		// Skip if already applied
		if sm.isApplied(migration, appliedMigrations) {
			continue
		}

		// Read migration file
		migrationSQL, err := os.ReadFile(migration.Path)
		if err != nil {
			return fmt.Errorf("failed to read migration %s: %w", migration.Name, err)
		}

		// Execute migration in a transaction
		tx, err := sm.dbPool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("failed to begin transaction: %w", err)
		}

		// Execute SQL
		if _, err := tx.Exec(ctx, string(migrationSQL)); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("failed to execute migration %s: %w", migration.Name, err)
		}

		// Record migration as applied
		if err := sm.recordMigration(ctx, tx, module.Name, migration.Name); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("failed to record migration: %w", err)
		}

		// Commit transaction
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("failed to commit migration: %w", err)
		}
	}

	return nil
}

// PendingMigrations returns the module's up-migration files that are present
// on disk but have no row in ir_module_migration yet. An empty result means
// the module's schema is up to date. It is used by Upgrade to detect a
// migration that was added without bumping __manifest__.json's version: such
// a migration would otherwise be skipped forever, because Upgrade used to
// return early whenever the installed version already equalled the manifest
// version.
func (sm *SchemaManager) PendingMigrations(ctx context.Context, module *Module) ([]Migration, error) {
	migrationsPath := filepath.Join(module.Path, "migrations")

	if _, err := os.Stat(migrationsPath); os.IsNotExist(err) {
		return nil, nil
	}

	migrations, err := sm.findMigrations(migrationsPath)
	if err != nil {
		return nil, fmt.Errorf("failed to find migrations: %w", err)
	}
	if len(migrations) == 0 {
		return nil, nil
	}

	applied, err := sm.getAppliedMigrations(ctx, module.Name)
	if err != nil {
		return nil, fmt.Errorf("failed to get applied migrations: %w", err)
	}

	var pending []Migration
	for _, migration := range migrations {
		if !sm.isApplied(migration, applied) {
			pending = append(pending, migration)
		}
	}
	return pending, nil
}

// DropSchema drops the database schema for a module (uninstallation)
func (sm *SchemaManager) DropSchema(ctx context.Context, module *Module) error {
	migrationsPath := filepath.Join(module.Path, "migrations")

	// Check if migrations directory exists
	if _, err := os.Stat(migrationsPath); os.IsNotExist(err) {
		// No migrations directory - nothing to drop
		return nil
	}

	// Find all down migration files (for uninstallation)
	downMigrations, err := sm.findDownMigrations(migrationsPath)
	if err != nil {
		return fmt.Errorf("failed to find down migrations: %w", err)
	}

	if len(downMigrations) == 0 {
		// No down migrations - try to find tables from up migrations and drop them
		// This is a fallback if down migrations don't exist
		return sm.dropTablesFromUpMigrations(ctx, module)
	}

	// Apply down migrations in reverse order
	for i := len(downMigrations) - 1; i >= 0; i-- {
		migration := downMigrations[i]

		// Read migration file
		migrationSQL, err := os.ReadFile(migration.Path)
		if err != nil {
			return fmt.Errorf("failed to read down migration %s: %w", migration.Name, err)
		}

		// Execute migration in a transaction
		tx, err := sm.dbPool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("failed to begin transaction: %w", err)
		}

		// Execute SQL
		if _, err := tx.Exec(ctx, string(migrationSQL)); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("failed to execute down migration %s: %w", migration.Name, err)
		}

		// Remove migration record
		if err := sm.removeMigrationRecord(ctx, tx, module.Name, migration.Name); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("failed to remove migration record: %w", err)
		}

		// Commit transaction
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("failed to commit down migration: %w", err)
		}
	}

	return nil
}

// findDownMigrations finds all down migration files
func (sm *SchemaManager) findDownMigrations(migrationsPath string) ([]Migration, error) {
	var migrations []Migration

	err := filepath.Walk(migrationsPath, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		// Look for .down.sql files
		if strings.HasSuffix(info.Name(), ".down.sql") {
			// Use the corresponding .up.sql filename as the migration name
			// This ensures consistency with how up migrations are recorded
			baseName := strings.TrimSuffix(info.Name(), ".down.sql")
			migrations = append(migrations, Migration{
				Name: baseName + ".up.sql",
				Path: path,
			})
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	// Sort migrations by name (reverse order for down migrations)
	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Name < migrations[j].Name
	})

	return migrations, nil
}

// dropTablesFromUpMigrations attempts to drop tables by parsing up migrations
// This is a fallback when down migrations don't exist
func (sm *SchemaManager) dropTablesFromUpMigrations(ctx context.Context, module *Module) error {
	migrationsPath := filepath.Join(module.Path, "migrations")
	migrations, err := sm.findMigrations(migrationsPath)
	if err != nil {
		return err
	}

	// Extract table names from CREATE TABLE statements
	// This is a simplified approach - in production, use proper SQL parsing
	var tables []string
	for _, migration := range migrations {
		content, err := os.ReadFile(migration.Path)
		if err != nil {
			continue
		}

		// Simple regex to find CREATE TABLE statements
		// In production, use a proper SQL parser
		contentStr := string(content)
		lines := strings.Split(contentStr, "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(strings.ToUpper(line), "CREATE TABLE") {
				// Extract table name (simplified)
				parts := strings.Fields(line)
				if len(parts) >= 3 {
					tableName := strings.Trim(parts[2], "`\"'")
					if !strings.Contains(tableName, "(") {
						tables = append(tables, tableName)
					}
				}
			}
		}
	}

	// Drop tables in reverse order (to handle foreign keys)
	for i := len(tables) - 1; i >= 0; i-- {
		_, err := sm.dbPool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", tables[i]))
		if err != nil {
			// Log but continue - some tables might not exist
			fmt.Printf("Warning: failed to drop table %s: %v\n", tables[i], err)
		}
	}

	// Also remove migration records since we're dropping the tables
	for _, migration := range migrations {
		_, _ = sm.dbPool.Exec(ctx, `
			DELETE FROM ir_module_migration
			WHERE module_name = $1 AND migration_name = $2
		`, module.Name, migration.Name)
	}

	return nil
}

// removeMigrationRecord removes a migration record from the database
func (sm *SchemaManager) removeMigrationRecord(ctx context.Context, tx pgx.Tx, moduleName, migrationName string) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM ir_module_migration 
		WHERE module_name = $1 AND migration_name = $2
	`, moduleName, migrationName)
	return err
}

// Migration represents a migration file
type Migration struct {
	Name string
	Path string
}

// findMigrations finds all migration files in the migrations directory
func (sm *SchemaManager) findMigrations(migrationsPath string) ([]Migration, error) {
	var migrations []Migration

	err := filepath.Walk(migrationsPath, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Only process .sql files
		if !strings.HasSuffix(strings.ToLower(info.Name()), ".sql") {
			return nil
		}

		// Only process .up.sql files (skip .down.sql)
		if strings.HasSuffix(strings.ToLower(info.Name()), ".down.sql") {
			return nil
		}

		migrations = append(migrations, Migration{
			Name: info.Name(),
			Path: path,
		})

		return nil
	})

	if err != nil {
		return nil, err
	}

	// Sort migrations by name (assuming naming convention like 000001_name.up.sql)
	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Name < migrations[j].Name
	})

	return migrations, nil
}

// getAppliedMigrations returns a list of applied migrations for a module
func (sm *SchemaManager) getAppliedMigrations(ctx context.Context, moduleName string) ([]string, error) {
	// Create migration tracking table if it doesn't exist
	createTableSQL := `
		CREATE TABLE IF NOT EXISTS ir_module_migration (
			id SERIAL PRIMARY KEY,
			module_name VARCHAR(255) NOT NULL,
			migration_name VARCHAR(255) NOT NULL,
			applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(module_name, migration_name)
		);
		CREATE INDEX IF NOT EXISTS idx_ir_module_migration_module ON ir_module_migration(module_name);
	`

	if _, err := sm.dbPool.Exec(ctx, createTableSQL); err != nil {
		return nil, fmt.Errorf("failed to create migration tracking table: %w", err)
	}

	// Query applied migrations
	rows, err := sm.dbPool.Query(ctx, `
		SELECT migration_name 
		FROM ir_module_migration 
		WHERE module_name = $1
		ORDER BY migration_name
	`, moduleName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var applied []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		applied = append(applied, name)
	}

	return applied, rows.Err()
}

// isApplied checks if a migration has been applied
func (sm *SchemaManager) isApplied(migration Migration, appliedMigrations []string) bool {
	for _, applied := range appliedMigrations {
		if applied == migration.Name {
			return true
		}
	}
	return false
}

// recordMigration records a migration as applied
func (sm *SchemaManager) recordMigration(ctx context.Context, tx pgx.Tx, moduleName, migrationName string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO ir_module_migration (module_name, migration_name)
		VALUES ($1, $2)
		ON CONFLICT (module_name, migration_name) DO NOTHING
	`, moduleName, migrationName)
	return err
}
