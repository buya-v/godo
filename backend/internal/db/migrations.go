package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// compatibilityColumnsSQL adds columns that later migrations rely on but that
// 000001_initial_schema and databases created by older bootstrap code lack.
// Every statement is idempotent and a no-op while its table does not exist.
const compatibilityColumnsSQL = `
	ALTER TABLE IF EXISTS ir_model ADD COLUMN IF NOT EXISTS transient BOOLEAN DEFAULT FALSE;
	ALTER TABLE IF EXISTS ir_sequence ADD COLUMN IF NOT EXISTS company_id INTEGER;
	ALTER TABLE IF EXISTS ir_sequence ADD COLUMN IF NOT EXISTS use_date_range BOOLEAN DEFAULT FALSE;
`

// RunMigrations applies pending core SQL migrations in lexical order. It is
// safe to call on every server start; each migration is recorded atomically.
func RunMigrations(ctx context.Context, pool *Pool, migrationsPath string) error {
	files, err := filepath.Glob(filepath.Join(migrationsPath, "*.up.sql"))
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("no migrations found in %s", migrationsPath)
	}
	sort.Strings(files)
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version VARCHAR(255) PRIMARY KEY, applied_at TIMESTAMP NOT NULL DEFAULT NOW())`); err != nil {
		return fmt.Errorf("create migration ledger: %w", err)
	}
	for _, file := range files {
		name := filepath.Base(file)
		var applied bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version=$1)`, name).Scan(&applied); err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if applied {
			continue
		}
		sql, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		// Older development databases may contain objects created before the
		// migration ledger was introduced. Make index DDL replay-safe while
		// preserving the migration's transactional semantics.
		sqlText := string(sql)
		sqlText = strings.ReplaceAll(sqlText, "CREATE UNIQUE INDEX ", "CREATE UNIQUE INDEX IF NOT EXISTS ")
		sqlText = strings.ReplaceAll(sqlText, "CREATE INDEX ", "CREATE INDEX IF NOT EXISTS ")
		sqlText = strings.ReplaceAll(sqlText, "IF NOT EXISTS IF NOT EXISTS", "IF NOT EXISTS")
		tx, err := pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", name, err)
		}
		// Run before every migration, not once up front: on a fresh database
		// ir_model and ir_sequence do not exist until 000001 creates them,
		// without these columns, and 000014/000019 then need them.
		if _, err = tx.Exec(ctx, compatibilityColumnsSQL); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("prepare compatibility columns for %s: %w", name, err)
		}
		if _, err = tx.Exec(ctx, sqlText); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("execute migration %s: %w", name, err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, name); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err = tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
	}
	return nil
}
