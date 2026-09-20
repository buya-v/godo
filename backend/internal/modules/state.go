package modules

import (
	"context"

	"github.com/buya-v/godo/internal/db"
)

// StateManager handles module state management in the database
type StateManager struct {
	dbPool db.Querier
}

// NewStateManager creates a new state manager
func NewStateManager(dbPool db.Querier) *StateManager {
	return &StateManager{
		dbPool: dbPool,
	}
}

// ModuleState represents a module's installation state
type ModuleState string

const (
	StateUninstalled ModuleState = "uninstalled"
	StateInstalled   ModuleState = "installed"
	StateToUpgrade   ModuleState = "to_upgrade"
	StateToRemove    ModuleState = "to_remove"
)

// GetState retrieves a module's state from the database
func (sm *StateManager) GetState(ctx context.Context, moduleName string) (ModuleState, error) {
	// Ensure ir_module_module table exists
	if err := sm.ensureTableExists(ctx); err != nil {
		return StateUninstalled, err
	}

	var state string
	err := sm.dbPool.QueryRow(ctx, `
		SELECT state 
		FROM ir_module_module 
		WHERE name = $1
	`, moduleName).Scan(&state)

	if err != nil {
		// Module not in database, assume uninstalled
		return StateUninstalled, nil
	}

	return ModuleState(state), nil
}

// SetState sets a module's state in the database
func (sm *StateManager) SetState(ctx context.Context, moduleName string, state ModuleState, version string) error {
	if err := sm.ensureTableExists(ctx); err != nil {
		return err
	}

	_, err := sm.dbPool.Exec(ctx, `
		INSERT INTO ir_module_module (name, state, installed_version, latest_version)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (name) 
		DO UPDATE SET 
			state = EXCLUDED.state,
			installed_version = CASE WHEN EXCLUDED.state = 'installed' THEN EXCLUDED.installed_version ELSE ir_module_module.installed_version END,
			latest_version = EXCLUDED.latest_version,
			write_date = CURRENT_TIMESTAMP
	`, moduleName, string(state), version, version)

	return err
}

// ListInstalledModules returns a list of installed module names
func (sm *StateManager) ListInstalledModules(ctx context.Context) ([]string, error) {
	if err := sm.ensureTableExists(ctx); err != nil {
		return nil, err
	}

	rows, err := sm.dbPool.Query(ctx, `
		SELECT name 
		FROM ir_module_module 
		WHERE state = 'installed'
		ORDER BY name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var modules []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		modules = append(modules, name)
	}

	return modules, rows.Err()
}

// RegisterModule registers a module in the database (if not already registered)
func (sm *StateManager) RegisterModule(ctx context.Context, module *Module) error {
	if err := sm.ensureTableExists(ctx); err != nil {
		return err
	}

	_, err := sm.dbPool.Exec(ctx, `
		INSERT INTO ir_module_module (name, shortdesc, description, author, website, latest_version, state)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (name) DO NOTHING
	`,
		module.Name,
		module.Manifest.Name,
		module.Manifest.Description,
		module.Manifest.Author,
		module.Manifest.Website,
		module.Manifest.Version,
		StateUninstalled,
	)

	return err
}

// GetInstalledVersion returns the installed version of a module
func (sm *StateManager) GetInstalledVersion(ctx context.Context, moduleName string) (string, error) {
	if err := sm.ensureTableExists(ctx); err != nil {
		return "", err
	}

	var version string
	err := sm.dbPool.QueryRow(ctx, `
		SELECT COALESCE(installed_version, '')
		FROM ir_module_module
		WHERE name = $1
	`, moduleName).Scan(&version)

	if err != nil {
		return "", nil // Module not found, return empty version
	}

	return version, nil
}

// UpdateLatestVersion updates the latest available version for a module
func (sm *StateManager) UpdateLatestVersion(ctx context.Context, moduleName, version string) error {
	if err := sm.ensureTableExists(ctx); err != nil {
		return err
	}

	_, err := sm.dbPool.Exec(ctx, `
		UPDATE ir_module_module
		SET latest_version = $2, write_date = CURRENT_TIMESTAMP
		WHERE name = $1
	`, moduleName, version)

	return err
}

// ListModulesNeedingUpgrade returns modules where latest_version > installed_version.
//
// This is a pure SQL projection over ir_module_module and deliberately does
// NOT consult the migration ledger: it has no access to module paths or the
// schema manager, and detecting a migration-only change requires comparing
// the on-disk migrations/ directory against ir_module_migration. That
// decision lives in the Installer's CheckForUpgrades, which is what the
// no-argument upgrade path (UpgradeAll) consumes. Callers that need
// migration-aware discovery must use that path, not this query.
func (sm *StateManager) ListModulesNeedingUpgrade(ctx context.Context) ([]ModuleUpgradeInfo, error) {
	if err := sm.ensureTableExists(ctx); err != nil {
		return nil, err
	}

	rows, err := sm.dbPool.Query(ctx, `
		SELECT name, COALESCE(installed_version, ''), COALESCE(latest_version, '')
		FROM ir_module_module
		WHERE state = 'installed'
		  AND latest_version IS NOT NULL
		  AND installed_version IS NOT NULL
		  AND latest_version != installed_version
		ORDER BY name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var modules []ModuleUpgradeInfo
	for rows.Next() {
		var info ModuleUpgradeInfo
		if err := rows.Scan(&info.Name, &info.InstalledVersion, &info.LatestVersion); err != nil {
			return nil, err
		}
		modules = append(modules, info)
	}

	return modules, rows.Err()
}

// MarkForUpgrade marks a module as needing upgrade
func (sm *StateManager) MarkForUpgrade(ctx context.Context, moduleName string) error {
	if err := sm.ensureTableExists(ctx); err != nil {
		return err
	}

	_, err := sm.dbPool.Exec(ctx, `
		UPDATE ir_module_module
		SET state = $2, write_date = CURRENT_TIMESTAMP
		WHERE name = $1 AND state = 'installed'
	`, moduleName, string(StateToUpgrade))

	return err
}

// ModuleUpgradeInfo contains information about a module that needs upgrading
type ModuleUpgradeInfo struct {
	Name             string
	InstalledVersion string
	LatestVersion    string
}

// ensureTableExists ensures the ir_module_module table exists with all required columns
func (sm *StateManager) ensureTableExists(ctx context.Context) error {
	// Create table if it doesn't exist
	createTableSQL := `
		CREATE TABLE IF NOT EXISTS ir_module_module (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL UNIQUE,
			shortdesc VARCHAR(255),
			description TEXT,
			author VARCHAR(255),
			website VARCHAR(255),
			installed_version VARCHAR(50),
			latest_version VARCHAR(50),
			state VARCHAR(50) DEFAULT 'uninstalled',
			create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_ir_module_module_name ON ir_module_module(name);
		CREATE INDEX IF NOT EXISTS idx_ir_module_module_state ON ir_module_module(state);
	`

	if _, err := sm.dbPool.Exec(ctx, createTableSQL); err != nil {
		return err
	}

	// Add missing columns if they don't exist (for existing tables)
	alterTableSQL := `
		DO $$ 
		BEGIN
			-- Add shortdesc if it doesn't exist
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'ir_module_module' AND column_name = 'shortdesc') THEN
				ALTER TABLE ir_module_module ADD COLUMN shortdesc VARCHAR(255);
			END IF;
			
			-- Add description if it doesn't exist
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'ir_module_module' AND column_name = 'description') THEN
				ALTER TABLE ir_module_module ADD COLUMN description TEXT;
			END IF;
			
			-- Add author if it doesn't exist
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'ir_module_module' AND column_name = 'author') THEN
				ALTER TABLE ir_module_module ADD COLUMN author VARCHAR(255);
			END IF;
			
			-- Add website if it doesn't exist
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'ir_module_module' AND column_name = 'website') THEN
				ALTER TABLE ir_module_module ADD COLUMN website VARCHAR(255);
			END IF;
			
			-- Add installed_version if it doesn't exist
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'ir_module_module' AND column_name = 'installed_version') THEN
				ALTER TABLE ir_module_module ADD COLUMN installed_version VARCHAR(50);
			END IF;
			
			-- Add latest_version if it doesn't exist
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'ir_module_module' AND column_name = 'latest_version') THEN
				ALTER TABLE ir_module_module ADD COLUMN latest_version VARCHAR(50);
			END IF;
			
			-- Add create_date if it doesn't exist
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'ir_module_module' AND column_name = 'create_date') THEN
				ALTER TABLE ir_module_module ADD COLUMN create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP;
			END IF;
			
			-- Add write_date if it doesn't exist
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'ir_module_module' AND column_name = 'write_date') THEN
				ALTER TABLE ir_module_module ADD COLUMN write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP;
			END IF;
		END $$;
	`

	_, err := sm.dbPool.Exec(ctx, alterTableSQL)
	return err
}
