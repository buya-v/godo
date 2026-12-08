package testutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// TestDB creates a test database connection
func TestDB(t *testing.T) *db.Pool {
	t.Helper()
	pool, err := newTestDBPool(10)
	if err != nil {
		handleTestDBUnavailable(t, fmt.Errorf("create test database pool: %w", err))
	}
	return pool
}

// handleTestDBUnavailable either fails or explicitly skips the current test.
// CI sets TEST_DB_REQUIRED=true so missing infrastructure is a hard failure;
// local unit-only runs remain usable and clearly report database-backed skips.
func handleTestDBUnavailable(t *testing.T, err error) {
	t.Helper()
	if os.Getenv("TEST_DB_REQUIRED") == "true" {
		t.Fatalf("Required test database is unavailable: %v", err)
	}
	t.Skipf("Skipping PostgreSQL-backed test: %v (set TEST_DB_REQUIRED=true to require it)", err)
}

// newTestDBPool creates a test database connection with the specified maximum
// number of connections. It returns an error instead of calling testing.T
// methods so it is safe to use from sync.Once initialization shared by
// parallel tests.
func newTestDBPool(maxConns int) (*db.Pool, error) {
	return newTestDBPoolWithObserver(maxConns, nil)
}

// newTestDBPoolWithObserver is newTestDBPool with a query observer attached.
func newTestDBPoolWithObserver(maxConns int, observer func(sql string)) (*db.Pool, error) {
	ctx := context.Background()

	// Get test database config from environment or use defaults
	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		host = "localhost"
	}

	port := 5433 // Default to docker-compose postgres_test port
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
		MaxConnections:  maxConns,
		MaxIdleConns:    maxConns / 2,
		ConnMaxLifetime: 5 * time.Minute,
		QueryObserver:   observer,
	}

	pool, err := db.NewPool(ctx, config)
	if err != nil {
		return nil, err
	}

	// Test connection
	if err := pool.HealthCheck(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return pool, nil
}

// SharedTestDB returns a shared database pool with migrations already applied.
// The pool is created once and reused across all tests in the process.
// Do NOT call CleanupTestDB on the returned pool.
func SharedTestDB(t *testing.T) *db.Pool {
	t.Helper()
	return getSharedPool(t)
}

// SharedTestDBWithQueryObserver returns a pool against the test database,
// migrated like SharedTestDB, that reports every executed SQL statement to
// observer. Unlike SharedTestDB it opens a fresh pool per call (closed at test
// cleanup), so use it only in the test that needs to assert query counts.
func SharedTestDBWithQueryObserver(t *testing.T, observer func(sql string)) *db.Pool {
	t.Helper()

	pool, err := newTestDBPoolWithObserver(10, observer)
	if err != nil {
		handleTestDBUnavailable(t, fmt.Errorf("create test database pool: %w", err))
	}
	if err := runMigrations(context.Background(), pool); err != nil {
		pool.Close()
		t.Fatalf("run test database migrations: %v", err)
	}
	t.Cleanup(pool.Close)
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
// CleanupTestDB closes the pool. It does NOT delete any data, despite the
// name: fixture rows are removed by the t.Cleanup that GetTestUserID and
// GetTestPartnerID register when they create them. The name is kept because
// callers already use it, but it should not be read as a promise to clean the
// database -- for years it was, and nothing was cleaning anything.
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

// TruncateAllTables truncates all test tables to ensure a clean state.
// This should be called at the start of each test package or between tests
// that need complete isolation.
func TruncateAllTables(ctx context.Context, pool *db.Pool) error {
	// Order matters due to foreign key constraints
	// Truncate in reverse dependency order
	tables := []string{
		"rule_group_rel",
		"ir_rule",
		"ir_model_fields_access",
		"ir_model_access",
		"ir_model_fields",
		"ir_model_data",
		"ir_translation",
		"ir_ui_view",
		"ir_ui_menu",
		"ir_actions_act_window",
		"ir_actions_server",
		"res_groups_users_rel",
		"res_groups",
		"res_users",
		"res_partner",
		"res_company",
		"ir_model",
	}

	for _, table := range tables {
		// Use TRUNCATE ... RESTART IDENTITY to reset sequences
		_, err := pool.Exec(ctx, fmt.Sprintf("TRUNCATE TABLE %s RESTART IDENTITY CASCADE", table))
		if err != nil {
			// Table might not exist, that's OK
			continue
		}
	}

	return nil
}

// SetupCleanTestDB sets up a test database with a clean state.
// Unlike SetupTestDB, this also truncates all tables to ensure isolation.
func SetupCleanTestDB(t *testing.T) *db.Pool {
	t.Helper()

	pool := SetupTestDB(t)
	ctx := context.Background()

	// Truncate all tables for a clean state
	if err := TruncateAllTables(ctx, pool); err != nil {
		t.Logf("Warning: failed to truncate some tables: %v", err)
	}

	return pool
}

// coreMigrationsPath returns backend/migrations, located from this source file
// so it works whatever package directory the test binary runs in.
func coreMigrationsPath() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "migrations")
}

// runMigrations runs database migrations
func runMigrations(ctx context.Context, pool *db.Pool) error {
	// A fresh database (CI, a new contributor's first run) starts from the real
	// core migrations, as the server does; the test schema below then layers on
	// top. A long-lived test database already has res_users and keeps its
	// existing behaviour: replaying all core migrations onto a schema they never
	// built is not safe.
	var hasUsers bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.res_users') IS NOT NULL`).Scan(&hasUsers); err != nil {
		return fmt.Errorf("check for existing schema: %w", err)
	}
	if !hasUsers {
		if err := db.RunMigrations(ctx, pool, coreMigrationsPath()); err != nil {
			return fmt.Errorf("apply core migrations to fresh test database: %w", err)
		}
		// res.partner and other mail.thread models delete their mail_followers,
		// mail_message and mail_activity rows on unlink, so those tables must
		// exist even in packages that never install the mail module.
		if err := db.RunMigrations(ctx, pool, filepath.Join(coreMigrationsPath(), "..", "modules", "mail", "migrations")); err != nil {
			return fmt.Errorf("apply mail migrations to fresh test database: %w", err)
		}
		// The core schema makes res_users.password NOT NULL; the test schema
		// never did, and many fixtures insert users without one.
		if _, err := pool.Exec(ctx, `ALTER TABLE res_users ALTER COLUMN password DROP NOT NULL`); err != nil {
			return fmt.Errorf("relax res_users.password for test fixtures: %w", err)
		}
	}

	// First, add missing columns to existing tables (idempotent)
	alterSQL := `
	-- ORM-007b: res.partner.industry exists before the industry_id column that
	-- references it (mirrors base module migration 000004_res_partner_industry).
	CREATE TABLE IF NOT EXISTS res_partner_industry (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255),
		full_name VARCHAR(255),
		active BOOLEAN DEFAULT TRUE
	);

	-- Add is_superuser column if it doesn't exist
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_users' AND column_name = 'is_superuser') THEN
			ALTER TABLE res_users ADD COLUMN is_superuser BOOLEAN DEFAULT false;
		END IF;
	END $$;

	-- Add is_company column to res_partner if it doesn't exist
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_partner' AND column_name = 'is_company') THEN
			ALTER TABLE res_partner ADD COLUMN is_company BOOLEAN DEFAULT false;
		END IF;
	END $$;

	-- Add parent_id column to res_partner if it doesn't exist
	-- (mirrors production migration 000029_add_res_partner_parent_id)
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_partner' AND column_name = 'parent_id') THEN
			ALTER TABLE res_partner ADD COLUMN parent_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL;
		END IF;
	END $$;

	-- Add city column to res_partner if it doesn't exist
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_partner' AND column_name = 'city') THEN
			ALTER TABLE res_partner ADD COLUMN city VARCHAR(255);
		END IF;
	END $$;

	-- Add the _rec_names_search columns and stored complete_name to res_partner
	-- if they don't exist (mirrors production migration
	-- 000050_res_partner_complete_name_search).
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_partner' AND column_name = 'ref') THEN
			ALTER TABLE res_partner ADD COLUMN ref VARCHAR(255);
		END IF;
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_partner' AND column_name = 'vat') THEN
			ALTER TABLE res_partner ADD COLUMN vat VARCHAR(255);
		END IF;
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_partner' AND column_name = 'company_registry') THEN
			ALTER TABLE res_partner ADD COLUMN company_registry VARCHAR(255);
		END IF;
		-- ORM-007b: the commercial-field many2one to res.partner.industry
		-- (mirrors base module migration 000004_res_partner_industry).
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_partner' AND column_name = 'industry_id') THEN
			ALTER TABLE res_partner ADD COLUMN industry_id INTEGER REFERENCES res_partner_industry(id) ON DELETE SET NULL;
		END IF;
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_partner' AND column_name = 'complete_name') THEN
			ALTER TABLE res_partner ADD COLUMN complete_name VARCHAR(255);
		END IF;
	END $$;

	-- Add the address type and company_name columns to res_partner if they
	-- don't exist (mirrors production migration
	-- 000053_res_partner_address_type_company_name).
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_partner' AND column_name = 'type') THEN
			ALTER TABLE res_partner ADD COLUMN type VARCHAR(255) DEFAULT 'contact';
		END IF;
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_partner' AND column_name = 'company_name') THEN
			ALTER TABLE res_partner ADD COLUMN company_name VARCHAR(255);
		END IF;
	END $$;

	-- Add write_date to ir_recent if it doesn't exist
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'ir_recent' AND column_name = 'write_date') THEN
			ALTER TABLE ir_recent ADD COLUMN write_date TIMESTAMP DEFAULT NOW();
		END IF;
	END $$;

	-- Add implementation to ir_sequence if it doesn't exist
	-- (mirrors production migration 000001_initial_schema)
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'ir_sequence' AND column_name = 'implementation') THEN
			ALTER TABLE ir_sequence ADD COLUMN implementation VARCHAR(50) DEFAULT 'standard';
		END IF;
	END $$;

	-- Add the Odoo 18 ir_cron failure bookkeeping and server-action link if they
	-- don't exist (mirrors production migration 000049). The CREATE TABLE below
	-- only helps a fresh schema; an existing test database already has ir_cron
	-- without these columns.
	DO $$
	BEGIN
		IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'ir_cron') THEN
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns
				WHERE table_name = 'ir_cron' AND column_name = 'failure_count') THEN
				ALTER TABLE ir_cron ADD COLUMN failure_count INTEGER DEFAULT 0;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns
				WHERE table_name = 'ir_cron' AND column_name = 'first_failure_date') THEN
				ALTER TABLE ir_cron ADD COLUMN first_failure_date TIMESTAMP;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns
				WHERE table_name = 'ir_cron' AND column_name = 'ir_actions_server_id') THEN
				ALTER TABLE ir_cron ADD COLUMN ir_actions_server_id INTEGER;
			END IF;
		END IF;
	END $$;
	`

	// Try to run alter statements (may fail if tables don't exist yet, that's OK)
	_, _ = pool.Exec(ctx, alterSQL)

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
		is_superuser BOOLEAN DEFAULT false,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW(),
		create_uid INTEGER,
		write_uid INTEGER
	);

	-- res_partner.industry_id references this table. alterSQL above also
	-- creates it, but on a fresh database alterSQL fails as a whole (its other
	-- statements need tables created below) and rolls the CREATE back with it.
	CREATE TABLE IF NOT EXISTS res_partner_industry (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255),
		full_name VARCHAR(255),
		active BOOLEAN DEFAULT TRUE
	);

	CREATE TABLE IF NOT EXISTS res_partner (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		email VARCHAR(255),
		phone VARCHAR(255),
		city VARCHAR(255),
		ref VARCHAR(255),
		vat VARCHAR(255),
		company_registry VARCHAR(255),
		industry_id INTEGER REFERENCES res_partner_industry(id) ON DELETE SET NULL,
		complete_name VARCHAR(255),
		active BOOLEAN DEFAULT true,
		is_company BOOLEAN DEFAULT false,
		parent_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW(),
		create_uid INTEGER,
		write_uid INTEGER
	);

	CREATE TABLE IF NOT EXISTS res_currency (
		id SERIAL PRIMARY KEY,
		name VARCHAR(8) NOT NULL,
		symbol VARCHAR(16) NOT NULL,
		full_name VARCHAR(128),
		rounding DOUBLE PRECISION DEFAULT 0.01,
		decimal_places INTEGER DEFAULT 2,
		position VARCHAR(8) DEFAULT 'after',
		iso_numeric INTEGER,
		currency_unit_label VARCHAR(64),
		currency_subunit_label VARCHAR(64),
		active BOOLEAN DEFAULT true,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW(),
		create_uid INTEGER,
		write_uid INTEGER
	);

	CREATE TABLE IF NOT EXISTS res_company (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		email VARCHAR(255),
		phone VARCHAR(255),
		website VARCHAR(255),
		currency_id INTEGER,
		-- VIEW-001: sale.order.validity_date is computed from the company's
		-- quotation validity. The reference defaults this to 30.
		quotation_validity_days INTEGER NOT NULL DEFAULT 30,
		active BOOLEAN DEFAULT true,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW(),
		create_uid INTEGER,
		write_uid INTEGER
	);

	-- res_company predates res_currency in existing test databases, where
	-- CREATE TABLE IF NOT EXISTS leaves the old shape alone.
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_company' AND column_name = 'currency_id') THEN
			ALTER TABLE res_company ADD COLUMN currency_id INTEGER;
		END IF;
	END $$;

	-- Same story for quotation_validity_days: existing shared test databases
	-- already carry the old res_company shape.
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_company' AND column_name = 'quotation_validity_days') THEN
			ALTER TABLE res_company ADD COLUMN quotation_validity_days INTEGER NOT NULL DEFAULT 30;
		END IF;
	END $$;

	CREATE TABLE IF NOT EXISTS res_groups (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		comment TEXT,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW(),
		create_uid INTEGER,
		write_uid INTEGER
	);

	CREATE TABLE IF NOT EXISTS res_groups_users_rel (
		uid INTEGER NOT NULL,
		gid INTEGER NOT NULL,
		PRIMARY KEY (uid, gid),
		FOREIGN KEY (uid) REFERENCES res_users(id) ON DELETE CASCADE,
		FOREIGN KEY (gid) REFERENCES res_groups(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS res_users_company_rel (
		user_id INTEGER NOT NULL REFERENCES res_users(id) ON DELETE CASCADE,
		company_id INTEGER NOT NULL REFERENCES res_company(id) ON DELETE CASCADE,
		PRIMARY KEY (user_id, company_id)
	);

	CREATE TABLE IF NOT EXISTS ir_model (
		id SERIAL PRIMARY KEY,
		model VARCHAR(255) UNIQUE NOT NULL,
		name VARCHAR(255) NOT NULL,
		state VARCHAR(50),
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW(),
		create_uid INTEGER,
		write_uid INTEGER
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
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW(),
		create_uid INTEGER,
		write_uid INTEGER,
		FOREIGN KEY (model_id) REFERENCES ir_model(id) ON DELETE CASCADE,
		FOREIGN KEY (group_id) REFERENCES res_groups(id) ON DELETE CASCADE
	);

	DROP TABLE IF EXISTS rule_group_rel CASCADE;
	DROP TABLE IF EXISTS ir_rule CASCADE;
	CREATE TABLE ir_rule (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		model_id INTEGER NOT NULL,
		domain_force TEXT,
		groups INTEGER[],
		active BOOLEAN DEFAULT true,
		global BOOLEAN DEFAULT false,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW(),
		create_uid INTEGER,
		write_uid INTEGER,
		FOREIGN KEY (model_id) REFERENCES ir_model(id) ON DELETE CASCADE
	);

	-- Rule-group relationship table for linking rules to groups
	CREATE TABLE rule_group_rel (
		rule_id INTEGER NOT NULL REFERENCES ir_rule(id) ON DELETE CASCADE,
		group_id INTEGER NOT NULL REFERENCES res_groups(id) ON DELETE CASCADE,
		PRIMARY KEY (rule_id, group_id)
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
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER
	);

	CREATE TABLE IF NOT EXISTS ir_model_data (
		id SERIAL PRIMARY KEY,
		module VARCHAR(255) NOT NULL,
		name VARCHAR(255) NOT NULL,
		model VARCHAR(255) NOT NULL,
		res_id INTEGER NOT NULL,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER,
		UNIQUE(module, name)
	);

	-- Drop and recreate ir_model_fields to match the real migrated schema.
	-- The hand-written version this replaces had DIVERGED from
	-- backend/migrations/: it named the type column field_type where the real
	-- one is ttype, carried a NOT NULL model varchar the real one does not
	-- have, keyed UNIQUE (model, name) instead of UNIQUE (model_id, name),
	-- and omitted relation, store, index, help and state entirely.
	-- The divergence was invisible because the single production reader,
	-- getFieldMetadata at internal/api/rest/views.go:813, selects imf.ttype
	-- and imf.relation and then tests only whether err is nil -- so against
	-- this table the query ALWAYS failed and silently fell back to the
	-- registry, meaning no test ever exercised the ir_model_fields branch.
	-- Nothing inserts into this table in any test (every test hit is
	-- ir_model_fields_access, a different table) and it held 0 rows, so
	-- recreating it is safe. DROP+CREATE rather than CREATE IF NOT EXISTS,
	-- following the ir_model_fields_access precedent below, because the old
	-- table already exists in a long-lived test database.
	DROP TABLE IF EXISTS ir_model_fields CASCADE;
	CREATE TABLE ir_model_fields (
		id SERIAL PRIMARY KEY,
		model_id INTEGER NOT NULL REFERENCES ir_model(id) ON DELETE CASCADE,
		name VARCHAR(255) NOT NULL,
		field_description TEXT,
		ttype VARCHAR(255) NOT NULL,
		relation VARCHAR(255),
		required BOOLEAN,
		readonly BOOLEAN,
		store BOOLEAN,
		index VARCHAR(255),
		help TEXT,
		state VARCHAR(255),
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
		write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
		UNIQUE(model_id, name)
	);

	CREATE TABLE IF NOT EXISTS ir_sequence (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		code VARCHAR(255) UNIQUE NOT NULL,
		implementation VARCHAR(50) DEFAULT 'standard',
		prefix VARCHAR(255),
		suffix VARCHAR(255),
		padding INTEGER DEFAULT 0,
		number_next INTEGER DEFAULT 1,
		number_increment INTEGER DEFAULT 1,
		use_date_range BOOLEAN DEFAULT FALSE,
		company_id INTEGER,
		active BOOLEAN DEFAULT TRUE,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER
	);

	CREATE TABLE IF NOT EXISTS ir_sequence_date_range (
		id SERIAL PRIMARY KEY,
		sequence_id INTEGER NOT NULL REFERENCES ir_sequence(id) ON DELETE CASCADE,
		date_from DATE NOT NULL,
		date_to DATE NOT NULL,
		number_next INTEGER NOT NULL DEFAULT 1,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER,
		UNIQUE (sequence_id, date_from, date_to)
	);

	CREATE TABLE IF NOT EXISTS ir_cron (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		model_name VARCHAR(255),
		code VARCHAR(255),
		cron_expression VARCHAR(255),
		interval_number INTEGER DEFAULT 1,
		interval_type VARCHAR(20) DEFAULT 'days',
		numbercall INTEGER DEFAULT -1,
		nextcall TIMESTAMP,
		lastcall TIMESTAMP,
		priority INTEGER DEFAULT 10,
		user_id INTEGER,
		active BOOLEAN DEFAULT TRUE,
		failure_count INTEGER DEFAULT 0,
		first_failure_date TIMESTAMP,
		ir_actions_server_id INTEGER,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER
	);

	CREATE TABLE IF NOT EXISTS ir_config_parameter (
		id SERIAL PRIMARY KEY,
		key VARCHAR(255) UNIQUE NOT NULL,
		value TEXT NOT NULL,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER
	);

	CREATE TABLE IF NOT EXISTS ir_attachment (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		type VARCHAR(20) DEFAULT 'binary',
		res_model VARCHAR(255),
		res_id INTEGER,
		res_field VARCHAR(255),
		datas BYTEA,
		url TEXT,
		store_fname VARCHAR(255),
		file_size INTEGER DEFAULT 0,
		mimetype VARCHAR(255),
		checksum VARCHAR(255),
		description TEXT,
		company_id INTEGER,
		public BOOLEAN DEFAULT FALSE,
		access_token VARCHAR(255),
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER
	);

	CREATE TABLE IF NOT EXISTS ir_favorite (
		id SERIAL PRIMARY KEY,
		user_id INTEGER NOT NULL,
		res_model VARCHAR(255) NOT NULL,
		res_id INTEGER NOT NULL,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(user_id, res_model, res_id)
	);

	CREATE TABLE IF NOT EXISTS ir_recent (
		id SERIAL PRIMARY KEY,
		user_id INTEGER NOT NULL,
		model_id VARCHAR(255) NOT NULL,
		res_id INTEGER NOT NULL,
		res_name VARCHAR(255),
		viewed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER,
		UNIQUE(user_id, model_id, res_id)
	);

	CREATE TABLE IF NOT EXISTS ir_filters (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		model_id VARCHAR(255) NOT NULL,
		domain TEXT,
		context TEXT,
		sort VARCHAR(255),
		user_id INTEGER,
		is_default BOOLEAN DEFAULT FALSE,
		active BOOLEAN DEFAULT TRUE,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER
	);

	-- Drop and recreate ir_model_fields_access to ensure proper schema
	DROP TABLE IF EXISTS ir_model_fields_access CASCADE;
	CREATE TABLE ir_model_fields_access (
		id SERIAL PRIMARY KEY,
		model_id INTEGER NOT NULL REFERENCES ir_model(id) ON DELETE CASCADE,
		field_name VARCHAR(255) NOT NULL,
		group_id INTEGER REFERENCES res_groups(id) ON DELETE CASCADE,
		perm_read BOOLEAN DEFAULT TRUE,
		perm_write BOOLEAN DEFAULT TRUE,
		perm_create BOOLEAN DEFAULT TRUE,
		active BOOLEAN DEFAULT TRUE,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER,
		UNIQUE(model_id, field_name, group_id)
	);

	-- Drop and recreate ir_translation to ensure proper schema
	DROP TABLE IF EXISTS ir_translation CASCADE;
	CREATE TABLE ir_translation (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		lang VARCHAR(10) NOT NULL,
		type VARCHAR(50),
		res_id INTEGER,
		src TEXT,
		value TEXT,
		state VARCHAR(50) DEFAULT 'translated',
		module VARCHAR(255),
		comments TEXT,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER,
		UNIQUE(name, res_id, lang)
	);
	CREATE INDEX idx_ir_translation_name_lang ON ir_translation(name, lang);
	CREATE INDEX idx_ir_translation_type ON ir_translation(type);

	-- UI Menus Table
	CREATE TABLE IF NOT EXISTS ir_ui_menu (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		parent_id INTEGER REFERENCES ir_ui_menu(id) ON DELETE CASCADE,
		action VARCHAR(255),
		sequence INTEGER DEFAULT 10,
		active BOOLEAN DEFAULT TRUE,
		-- ORM-005: ir.ui.menu.groups_id is an array-stored many2many in godo's
		-- schema (the Odoo relation/column1/column2 is not used here).
		groups_id INTEGER[],
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER
	);
	CREATE INDEX IF NOT EXISTS idx_ir_ui_menu_parent ON ir_ui_menu(parent_id);
	CREATE INDEX IF NOT EXISTS idx_ir_ui_menu_action ON ir_ui_menu(action);

	-- Existing shared test databases already carry the old ir_ui_menu shape, so
	-- CREATE TABLE IF NOT EXISTS would leave groups_id out.
	DO $$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = 'ir_ui_menu' AND column_name = 'groups_id') THEN
			ALTER TABLE ir_ui_menu ADD COLUMN groups_id INTEGER[];
		END IF;
	END $$;

	-- Window Actions Table (ir.actions.act_window)
	CREATE TABLE IF NOT EXISTS ir_actions_act_window (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		res_model VARCHAR(255) NOT NULL,
		view_mode VARCHAR(255) DEFAULT 'tree,form',
		domain TEXT,
		context TEXT,
		"limit" INTEGER DEFAULT 80,
		target VARCHAR(50) DEFAULT 'current',
		auto_refresh INTEGER DEFAULT 0,
		view_ids TEXT,
		view_id INTEGER,
		views TEXT,
		active BOOLEAN DEFAULT TRUE,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER
	);
	CREATE INDEX IF NOT EXISTS idx_ir_actions_act_window_model ON ir_actions_act_window(res_model);
	CREATE INDEX IF NOT EXISTS idx_ir_actions_act_window_active ON ir_actions_act_window(active);

	-- Server Actions Table (ir.actions.server).
	-- Mirrors production migrations 000011_add_actions_system and
	-- 000028_add_ir_actions_server_exec_fields so DB-backed server-action
	-- (ACT-003) tests exercise the real executor read path (INTEGER
	-- crud_model_id, TEXT value/child_ids).
	CREATE TABLE IF NOT EXISTS ir_actions_server (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		model_id INTEGER,
		model_name VARCHAR(255),
		state VARCHAR(50) DEFAULT 'code',
		code TEXT,
		condition TEXT,
		sequence INTEGER DEFAULT 10,
		active BOOLEAN DEFAULT TRUE,
		crud_model_id INTEGER,
		value TEXT,
		child_ids TEXT,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER,
		write_uid INTEGER
	);
	CREATE INDEX IF NOT EXISTS idx_ir_actions_server_model ON ir_actions_server(model_name);
	CREATE INDEX IF NOT EXISTS idx_ir_actions_server_active ON ir_actions_server(active);
	CREATE INDEX IF NOT EXISTS idx_ir_actions_server_crud_model ON ir_actions_server(crud_model_id);

	-- Workflow System Tables (mirrors production migration 000025_ir_workflow).
	-- The engine's GetWorkflow reads these, and the workflow integration tests
	-- use them directly; without them here the shared test schema has no
	-- ir_workflow* table and every test skips. Migration 000025 defines no
	-- ir_workflow_transition_group_rel table (allowed groups are the group_ids
	-- INTEGER[] column on ir_workflow_transition), so none is created here.
	CREATE TABLE IF NOT EXISTS ir_workflow (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		model VARCHAR(128) NOT NULL,
		state_field VARCHAR(64) DEFAULT 'state',
		active BOOLEAN DEFAULT TRUE,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
		write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
	);
	CREATE UNIQUE INDEX IF NOT EXISTS idx_ir_workflow_model ON ir_workflow(model) WHERE active = TRUE;
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_active ON ir_workflow(active);

	CREATE TABLE IF NOT EXISTS ir_workflow_state (
		id SERIAL PRIMARY KEY,
		workflow_id INTEGER NOT NULL REFERENCES ir_workflow(id) ON DELETE CASCADE,
		name VARCHAR(100) NOT NULL,
		label VARCHAR(255) NOT NULL,
		sequence INTEGER DEFAULT 10,
		description TEXT,
		fold BOOLEAN DEFAULT FALSE,
		is_start BOOLEAN DEFAULT FALSE,
		is_terminal BOOLEAN DEFAULT FALSE,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
		write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
		UNIQUE(workflow_id, name)
	);
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_state_workflow ON ir_workflow_state(workflow_id);
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_state_sequence ON ir_workflow_state(workflow_id, sequence);

	CREATE TABLE IF NOT EXISTS ir_workflow_transition (
		id SERIAL PRIMARY KEY,
		workflow_id INTEGER NOT NULL REFERENCES ir_workflow(id) ON DELETE CASCADE,
		name VARCHAR(255) NOT NULL,
		from_state_id INTEGER NOT NULL REFERENCES ir_workflow_state(id) ON DELETE CASCADE,
		to_state_id INTEGER NOT NULL REFERENCES ir_workflow_state(id) ON DELETE CASCADE,
		condition TEXT,
		action_type VARCHAR(50),
		action_data TEXT,
		group_ids INTEGER[],
		sequence INTEGER DEFAULT 10,
		active BOOLEAN DEFAULT TRUE,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
		write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
		UNIQUE(workflow_id, from_state_id, to_state_id)
	);
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_transition_workflow ON ir_workflow_transition(workflow_id);
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_transition_from ON ir_workflow_transition(from_state_id);
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_transition_to ON ir_workflow_transition(to_state_id);
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_transition_active ON ir_workflow_transition(active);

	CREATE TABLE IF NOT EXISTS ir_workflow_history (
		id SERIAL PRIMARY KEY,
		workflow_id INTEGER NOT NULL REFERENCES ir_workflow(id) ON DELETE CASCADE,
		model VARCHAR(128) NOT NULL,
		record_id INTEGER NOT NULL,
		from_state VARCHAR(100),
		to_state VARCHAR(100) NOT NULL,
		transition_id INTEGER REFERENCES ir_workflow_transition(id) ON DELETE SET NULL,
		user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
		reason TEXT,
		create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
		write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
	);
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_history_model_record ON ir_workflow_history(model, record_id);
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_history_workflow ON ir_workflow_history(workflow_id);
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_history_user ON ir_workflow_history(user_id);
	CREATE INDEX IF NOT EXISTS idx_ir_workflow_history_date ON ir_workflow_history(create_date DESC);

	-- Realtime bus table (mirrors production migration 000061_bus_bus).
	-- bus_bus is not a mail table but every committed message_post stores one
	-- notification per follower, so without it the mail and workflow
	-- integration tests fail on 'relation bus_bus does not exist'.
	CREATE TABLE IF NOT EXISTS bus_bus (
		id SERIAL PRIMARY KEY,
		channel TEXT NOT NULL,
		message JSONB NOT NULL,
		create_date TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX IF NOT EXISTS bus_bus_channel_id_idx ON bus_bus(channel, id);
	`

	if _, err := pool.Exec(ctx, migrationSQL); err != nil {
		return err
	}

	// Columns that individual tests add with ALTER TABLE ... ADD COLUMN IF NOT
	// EXISTS. On a fresh database the first such ALTER really changes the
	// table while parallel tests hold cached plans on it, and those fail with
	// "cached plan must not change result type". Adding them here, before any
	// test runs, makes every in-test ALTER a no-op. Keep in sync with:
	//   grep -rn 'ADD COLUMN IF NOT EXISTS' --include='*_test.go'
	if _, err := pool.Exec(ctx, `
		ALTER TABLE res_users ADD COLUMN IF NOT EXISTS partner_id INTEGER;
		ALTER TABLE res_users ADD COLUMN IF NOT EXISTS display_name VARCHAR(255);
		ALTER TABLE res_users ADD COLUMN IF NOT EXISTS sequence INTEGER DEFAULT 10;
		ALTER TABLE res_users ADD COLUMN IF NOT EXISTS company_id INTEGER;
		-- Core migration 000068. A fresh database gets it from RunMigrations;
		-- the long-lived shared test database does not re-run migrations.
		ALTER TABLE res_users ADD COLUMN IF NOT EXISTS security_version BIGINT NOT NULL DEFAULT 1;
		ALTER TABLE res_partner ADD COLUMN IF NOT EXISTS city VARCHAR(255);
		ALTER TABLE ir_recent ADD COLUMN IF NOT EXISTS write_date TIMESTAMP DEFAULT NOW();
		ALTER TABLE IF EXISTS ir_actions_report ADD COLUMN IF NOT EXISTS binding_model_id INTEGER;
	`); err != nil {
		return fmt.Errorf("add columns tests otherwise add mid-run: %w", err)
	}

	// A real install seeds a company and user 1 (admin); fixtures reference
	// user 1 by foreign key. Some tests delete or recreate users, so restore
	// both on every setup, not only on a fresh database. Idempotent.
	if _, err := pool.Exec(ctx, `
		INSERT INTO res_company (id, name) VALUES (1, 'Test Company') ON CONFLICT (id) DO NOTHING;
		SELECT setval('res_company_id_seq', GREATEST((SELECT MAX(id) FROM res_company), 1));
		INSERT INTO res_users (id, name, login, active, is_superuser, company_id)
			SELECT 1, 'Administrator',
				CASE WHEN EXISTS (SELECT 1 FROM res_users WHERE login = 'admin') THEN 'admin_seed_1' ELSE 'admin' END,
				TRUE, TRUE, 1
			WHERE NOT EXISTS (SELECT 1 FROM res_users WHERE id = 1)
			ON CONFLICT DO NOTHING;
		SELECT setval('res_users_id_seq', GREATEST((SELECT MAX(id) FROM res_users), 1));
	`); err != nil {
		return fmt.Errorf("seed test company and user 1: %w", err)
	}
	return nil
}

// testUserCounter is used to generate unique logins across multiple calls in the same test
var testUserCounter int64

// GetTestUserID creates a test user and returns its ID
func GetTestUserID(ctx context.Context, pool *db.Pool, t *testing.T) int64 {
	t.Helper()

	// Use atomic increment and include process ID for cross-process uniqueness
	counter := atomic.AddInt64(&testUserCounter, 1)
	login := fmt.Sprintf("testuser_%d_%d_%d", os.Getpid(), time.Now().UnixNano(), counter)

	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, "Test User", login, "test@example.com", "hashed_password", true).Scan(&id)

	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Delete the row when the test finishes. Without this every call leaked a
	// user permanently: the shared test database had accumulated 46,000 of them,
	// which is what turned a routine module-install test into a package that
	// exceeded its timeout. Every foreign key pointing at res_users is either
	// SET NULL (the create_uid/write_uid audit columns) or CASCADE
	// (res_groups_users_rel, res_users_company_rel), so the delete cannot be
	// blocked and cannot orphan a row.
	registerTestRowCleanup(t, pool, "res_users", id)

	return id
}

// testPartnerCounter is used to generate unique names for test partners
var testPartnerCounter int64

// GetTestPartnerID creates a test partner and returns its ID
func GetTestPartnerID(ctx context.Context, pool *db.Pool, t *testing.T) int64 {
	t.Helper()

	// Use atomic increment for uniqueness
	counter := atomic.AddInt64(&testPartnerCounter, 1)
	name := fmt.Sprintf("Test Partner %d_%d", os.Getpid(), counter)
	email := fmt.Sprintf("partner_%d_%d@example.com", os.Getpid(), counter)

	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, phone, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, name, email, "123456789", true).Scan(&id)

	if err != nil {
		t.Fatalf("Failed to create test partner: %v", err)
	}

	// Same leak as GetTestUserID; nothing references res_partner with a
	// blocking delete rule.
	registerTestRowCleanup(t, pool, "res_partner", id)

	return id
}

// registerTestRowCleanup deletes a fixture row when the test that created it
// finishes.
//
// A failure to delete is logged, not fatal: the test itself has already done
// its work by then, and failing it for a cleanup problem would report the wrong
// thing. A row left behind is the old behaviour, so this can only improve on it.
func registerTestRowCleanup(t *testing.T, pool *db.Pool, table string, id int64) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE id = $1", table), id); err != nil {
			t.Logf("cleanup: failed to delete %s id=%d: %v", table, id, err)
		}
	})
}
