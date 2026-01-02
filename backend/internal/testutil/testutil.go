package testutil

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"godo/internal/db"
	"godo/internal/orm/registry"
)

// TestDB creates a test database connection
func TestDB(t *testing.T) *db.Pool {
	t.Helper()

	ctx := context.Background()

	// Get test database config from environment or use defaults
	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		host = "localhost"
	}

	port := 5432
	if portStr := os.Getenv("TEST_DB_PORT"); portStr != "" {
		fmt.Sscanf(portStr, "%d", &port)
	}

	user := os.Getenv("TEST_DB_USER")
	if user == "" {
		user = "godo" // align with docker-compose defaults
	}

	password := os.Getenv("TEST_DB_PASSWORD")
	if password == "" {
		password = "godo" // align with docker-compose defaults
	}

	dbName := os.Getenv("TEST_DB_NAME")
	if dbName == "" {
		dbName = "godo_test" // align with docker-compose postgres_test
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
		t.Fatalf("Failed to create test database pool: %v", err)
	}

	// Test connection
	if err := pool.HealthCheck(ctx); err != nil {
		t.Fatalf("Failed to ping test database: %v", err)
	}

	return pool
}

// SetupTestDB sets up a test database with schema
func SetupTestDB(t *testing.T) *db.Pool {
	t.Helper()

	pool := TestDB(t)
	ctx := context.Background()

	// Run migrations
	if err := runMigrations(ctx, pool); err != nil {
		t.Fatalf("Failed to run migrations: %v", err)
	}

	return pool
}

// CleanupTestDB cleans up test database
func CleanupTestDB(t *testing.T, pool *db.Pool) {
	t.Helper()
	if pool != nil {
		pool.Close()
	}
}

// SetupTestRegistry creates a test registry (without loading models to avoid import cycles)
func SetupTestRegistry(t *testing.T) *registry.Registry {
	t.Helper()

	reg := registry.GetRegistry()
	// Note: Models should be loaded separately in tests that need them
	return reg
}

// TruncateTable truncates a table (useful for test cleanup)
func TruncateTable(ctx context.Context, pool *db.Pool, table string) error {
	_, err := pool.Exec(ctx, fmt.Sprintf("TRUNCATE TABLE %s CASCADE", table))
	return err
}

// runMigrations runs database migrations
func runMigrations(ctx context.Context, pool *db.Pool) error {
	// Read and execute migration files
	migrationSQL := `
	-- Create core tables if they don't exist
	CREATE TABLE IF NOT EXISTS res_users (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		login VARCHAR(255) UNIQUE NOT NULL,
		email VARCHAR(255),
		password VARCHAR(255),
		active BOOLEAN DEFAULT true,
		created_at TIMESTAMP DEFAULT NOW(),
		updated_at TIMESTAMP DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS res_partner (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		email VARCHAR(255),
		phone VARCHAR(255),
		active BOOLEAN DEFAULT true,
		created_at TIMESTAMP DEFAULT NOW(),
		updated_at TIMESTAMP DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS res_company (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		email VARCHAR(255),
		phone VARCHAR(255),
		website VARCHAR(255),
		active BOOLEAN DEFAULT true,
		created_at TIMESTAMP DEFAULT NOW(),
		updated_at TIMESTAMP DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS res_groups (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		comment TEXT,
		created_at TIMESTAMP DEFAULT NOW(),
		updated_at TIMESTAMP DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS res_groups_users_rel (
		uid INTEGER NOT NULL,
		gid INTEGER NOT NULL,
		PRIMARY KEY (uid, gid),
		FOREIGN KEY (uid) REFERENCES res_users(id) ON DELETE CASCADE,
		FOREIGN KEY (gid) REFERENCES res_groups(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS ir_model (
		id SERIAL PRIMARY KEY,
		model VARCHAR(255) UNIQUE NOT NULL,
		name VARCHAR(255) NOT NULL,
		state VARCHAR(50),
		created_at TIMESTAMP DEFAULT NOW(),
		updated_at TIMESTAMP DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS ir_model_access (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		model_id INTEGER NOT NULL,
		group_id INTEGER,
		perm_read BOOLEAN DEFAULT false,
		perm_write BOOLEAN DEFAULT false,
		perm_create BOOLEAN DEFAULT false,
		perm_unlink BOOLEAN DEFAULT false,
		active BOOLEAN DEFAULT true,
		created_at TIMESTAMP DEFAULT NOW(),
		updated_at TIMESTAMP DEFAULT NOW(),
		FOREIGN KEY (model_id) REFERENCES ir_model(id) ON DELETE CASCADE,
		FOREIGN KEY (group_id) REFERENCES res_groups(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS ir_rule (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		model_id INTEGER NOT NULL,
		domain TEXT,
		groups_ids INTEGER[],
		active BOOLEAN DEFAULT true,
		global BOOLEAN DEFAULT false,
		created_at TIMESTAMP DEFAULT NOW(),
		updated_at TIMESTAMP DEFAULT NOW(),
		FOREIGN KEY (model_id) REFERENCES ir_model(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS ir_ui_view (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		model VARCHAR(255) NOT NULL,
		type VARCHAR(50) NOT NULL,
		arch TEXT NOT NULL,
		inherit_id INTEGER REFERENCES ir_ui_view(id) ON DELETE CASCADE,
		priority INTEGER DEFAULT 16,
		active BOOLEAN DEFAULT TRUE,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS ir_model_data (
		id SERIAL PRIMARY KEY,
		module VARCHAR(255) NOT NULL,
		name VARCHAR(255) NOT NULL,
		model VARCHAR(255) NOT NULL,
		res_id INTEGER NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(module, name)
	);
	`

	_, err := pool.Exec(ctx, migrationSQL)
	return err
}

// GetTestUserID creates a test user and returns its ID
func GetTestUserID(ctx context.Context, pool *db.Pool, t *testing.T) int64 {
	t.Helper()

	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, "Test User", fmt.Sprintf("testuser_%s", t.Name()), "test@example.com", "hashed_password", true).Scan(&id)

	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	return id
}

// GetTestPartnerID creates a test partner and returns its ID
func GetTestPartnerID(ctx context.Context, pool *db.Pool, t *testing.T) int64 {
	t.Helper()

	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, phone, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Test Partner", "partner@example.com", "123456789", true).Scan(&id)

	if err != nil {
		t.Fatalf("Failed to create test partner: %v", err)
	}

	return id
}
