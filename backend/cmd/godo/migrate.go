package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/rs/zerolog/log"
)

func handleMigrate(dbPool *db.Pool, args []string) {
	if len(args) < 1 {
		printMigrateUsage()
		os.Exit(1)
	}

	command := args[0]
	ctx := context.Background()

	switch command {
	case "up":
		handleMigrateUp(ctx, dbPool, args[1:])
	case "down":
		handleMigrateDown(ctx, dbPool, args[1:])
	case "status":
		handleMigrateStatus(ctx, dbPool)
	case "create":
		handleMigrateCreate(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown migrate command: %s\n", command)
		printMigrateUsage()
		os.Exit(1)
	}
}

func printMigrateUsage() {
	fmt.Fprintf(os.Stderr, `Usage: godo migrate <command> [arguments]

Commands:
  up [migration]      Run pending migrations (or specific migration)
  down <migration>    Rollback a specific migration
  status              Show migration status
  create <name>       Create new migration files

Examples:
  godo migrate up                                Run all pending migrations
  godo migrate up 000005_add_users.up.sql        Run specific migration
  godo migrate down 000005_add_users             Rollback migration
  godo migrate status                            Show migration status
  godo migrate create add_users                  Create new migration
  godo migrate create add_orders --module sales  Create module migration
`)
}

func handleMigrateUp(ctx context.Context, dbPool *db.Pool, args []string) {
	migrationsPath := "./backend/migrations"
	if _, err := os.Stat(migrationsPath); os.IsNotExist(err) {
		migrationsPath = "./migrations"
	}

	// Get all migration files
	files, err := filepath.Glob(filepath.Join(migrationsPath, "*.up.sql"))
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to list migration files")
	}

	// Sort files by name
	sort.Strings(files)

	// If specific migration specified, only run that one
	if len(args) > 0 {
		targetMigration := args[0]
		if !strings.HasSuffix(targetMigration, ".up.sql") {
			targetMigration = targetMigration + ".up.sql"
		}
		targetPath := filepath.Join(migrationsPath, targetMigration)
		runMigration(ctx, dbPool, targetPath, "up")
		return
	}

	// Run all pending migrations
	for _, file := range files {
		migrationName := filepath.Base(file)
		if !isMigrationApplied(ctx, dbPool, migrationName) {
			fmt.Printf("Running migration: %s\n", migrationName)
			if err := runMigration(ctx, dbPool, file, "up"); err != nil {
				log.Error().Err(err).Str("file", file).Msg("Migration failed")
				os.Exit(1)
			}
			fmt.Printf("✓ Migration %s applied successfully\n", migrationName)
		} else {
			fmt.Printf("- Migration %s already applied\n", migrationName)
		}
	}
}

func handleMigrateDown(ctx context.Context, dbPool *db.Pool, args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: godo migrate down <migration_file>\n")
		os.Exit(1)
	}

	migrationsPath := "./backend/migrations"
	if _, err := os.Stat(migrationsPath); os.IsNotExist(err) {
		migrationsPath = "./migrations"
	}

	migrationName := args[0]
	if !strings.HasSuffix(migrationName, ".down.sql") {
		migrationName = migrationName + ".down.sql"
	}

	// Find corresponding down migration
	downFile := filepath.Join(migrationsPath, migrationName)
	if _, err := os.Stat(downFile); os.IsNotExist(err) {
		// Try to find by base name
		baseName := strings.TrimSuffix(migrationName, ".down.sql")
		downFile = filepath.Join(migrationsPath, baseName+".down.sql")
		if _, err := os.Stat(downFile); os.IsNotExist(err) {
			log.Fatal().Str("file", migrationName).Msg("Down migration file not found")
		}
	}

	fmt.Printf("Rolling back migration: %s\n", filepath.Base(downFile))
	if err := runMigration(ctx, dbPool, downFile, "down"); err != nil {
		log.Fatal().Err(err).Msg("Migration rollback failed")
	}
	fmt.Printf("✓ Migration rolled back successfully\n")
}

func handleMigrateStatus(ctx context.Context, dbPool *db.Pool) {
	migrationsPath := "./backend/migrations"
	if _, err := os.Stat(migrationsPath); os.IsNotExist(err) {
		migrationsPath = "./migrations"
	}

	// Get all migration files
	files, err := filepath.Glob(filepath.Join(migrationsPath, "*.up.sql"))
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to list migration files")
	}

	sort.Strings(files)

	fmt.Println("Migration Status:")
	fmt.Println(strings.Repeat("-", 60))
	fmt.Printf("%-40s %s\n", "Migration", "Status")
	fmt.Println(strings.Repeat("-", 60))

	for _, file := range files {
		migrationName := filepath.Base(file)
		status := "Pending"
		if isMigrationApplied(ctx, dbPool, migrationName) {
			status = "Applied"
		}
		fmt.Printf("%-40s %s\n", migrationName, status)
	}
}

func runMigration(ctx context.Context, dbPool *db.Pool, filePath string, direction string) error {
	sql, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read migration file: %w", err)
	}

	// Execute migration in a transaction
	tx, err := dbPool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		return fmt.Errorf("failed to execute migration: %w", err)
	}

	// Record migration if it's an up migration
	if direction == "up" {
		migrationName := filepath.Base(filePath)
		_, err = tx.Exec(ctx, `
			INSERT INTO schema_migrations (version, applied_at)
			VALUES ($1, NOW())
			ON CONFLICT (version) DO NOTHING
		`, migrationName)
		if err != nil {
			// Table might not exist, that's okay for now
			log.Debug().Err(err).Msg("Could not record migration (table may not exist)")
		}
	}

	return tx.Commit(ctx)
}

func isMigrationApplied(ctx context.Context, dbPool *db.Pool, migrationName string) bool {
	// Check if migration table exists
	var exists bool
	err := dbPool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT FROM information_schema.tables 
			WHERE table_schema = 'public' 
			AND table_name = 'schema_migrations'
		)
	`).Scan(&exists)

	if err != nil || !exists {
		return false
	}

	// Check if migration is recorded
	var count int
	err = dbPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM schema_migrations WHERE version = $1
	`, migrationName).Scan(&count)

	return err == nil && count > 0
}

func handleMigrateCreate(args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, `Usage: godo migrate create <name> [options]

Options:
  --module <name>    Create migration in module's migrations directory

Examples:
  godo migrate create add_users
  godo migrate create add_orders --module sales
`)
		os.Exit(1)
	}

	migrationName := args[0]
	moduleName := ""

	// Parse optional flags
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--module", "-m":
			if i+1 < len(args) {
				moduleName = args[i+1]
				i++
			}
		}
	}

	// Determine migrations path
	var migrationsPath string
	if moduleName != "" {
		// Module-specific migration
		modulePath := findModulePathForMigration(moduleName)
		if modulePath == "" {
			fmt.Fprintf(os.Stderr, "Error: Module '%s' not found\n", moduleName)
			os.Exit(1)
		}
		migrationsPath = filepath.Join(modulePath, "migrations")
	} else {
		// Core migrations
		migrationsPath = "./backend/migrations"
		if _, err := os.Stat(migrationsPath); os.IsNotExist(err) {
			migrationsPath = "./migrations"
		}
	}

	// Ensure migrations directory exists
	if err := os.MkdirAll(migrationsPath, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating migrations directory: %v\n", err)
		os.Exit(1)
	}

	// Find next migration number
	entries, err := os.ReadDir(migrationsPath)
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error reading migrations directory: %v\n", err)
		os.Exit(1)
	}

	maxNum := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".up.sql") {
			var num int
			fmt.Sscanf(entry.Name(), "%06d_", &num)
			if num > maxNum {
				maxNum = num
			}
		}
	}

	nextNum := maxNum + 1

	// Create migration files
	upFile := filepath.Join(migrationsPath, fmt.Sprintf("%06d_%s.up.sql", nextNum, migrationName))
	downFile := filepath.Join(migrationsPath, fmt.Sprintf("%06d_%s.down.sql", nextNum, migrationName))

	upContent := fmt.Sprintf(`-- Migration: %s
-- Created: %s
--
-- Add your SQL statements here

`, migrationName, strings.Split(filepath.Base(upFile), ".")[0])

	downContent := fmt.Sprintf(`-- Rollback: %s
--
-- Add your rollback SQL statements here

`, migrationName)

	if err := os.WriteFile(upFile, []byte(upContent), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating up migration: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(downFile, []byte(downContent), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating down migration: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ Migration files created:\n")
	fmt.Printf("  - %s\n", upFile)
	fmt.Printf("  - %s\n", downFile)
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Printf("  1. Edit %s with your SQL statements\n", upFile)
	fmt.Printf("  2. Edit %s with rollback statements\n", downFile)
	fmt.Println("  3. Run 'godo migrate up' to apply")
}

func findModulePathForMigration(moduleName string) string {
	paths := []string{
		filepath.Join("./modules", moduleName),
		filepath.Join("./backend/modules", moduleName),
		filepath.Join("/app/modules", moduleName),
	}

	for _, p := range paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			return p
		}
	}
	return ""
}
