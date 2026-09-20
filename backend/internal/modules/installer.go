package modules

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"

	"github.com/rs/zerolog/log"
)

// ErrAlreadyUpToDate is returned by Upgrade when the module's manifest version
// already matches the installed version and it has no unrecorded migrations.
// It is a successful no-op rather than a failure: callers should report that
// the module is already up to date instead of claiming it was upgraded.
var ErrAlreadyUpToDate = errors.New("module already up to date")

// Installer handles module installation
type Installer struct {
	discoverer    *Discoverer
	loader        *Loader
	dbPool        *db.Pool
	schemaManager *SchemaManager
	hookManager   *HookManager
	stateManager  *StateManager
	registry      *registry.Registry

	// opMu serializes lifecycle operations so their temporary transaction
	// bindings (loader/schemaManager/stateManager/txQuerier) cannot be
	// observed or mutated concurrently.
	opMu sync.Mutex
	// txQuerier is non-nil only while a lifecycle operation runs. Sub-steps
	// that perform direct database work (view inheritance, model bootstrap,
	// module-data removal) use it so their statements join the operation's
	// single transaction.
	txQuerier db.Querier
}

// NewInstaller creates a new module installer
func NewInstaller(discoverer *Discoverer, loader *Loader, dbPool *db.Pool, reg *registry.Registry) *Installer {
	return &Installer{
		discoverer:    discoverer,
		loader:        loader,
		dbPool:        dbPool,
		schemaManager: NewSchemaManager(dbPool),
		hookManager:   NewHookManager(),
		stateManager:  NewStateManager(dbPool),
		registry:      reg,
	}
}

// q returns the database handle used by a running lifecycle operation. While
// an operation is in flight every statement must join its transaction so that
// the whole install/upgrade/uninstall is atomic; outside an operation the
// statements run directly on the pool.
func (i *Installer) q() db.Querier {
	if i.txQuerier != nil {
		return i.txQuerier
	}
	return i.dbPool
}

// runInTransaction executes op inside a single database transaction and
// commits it only when op succeeds. Any error - or a crash mid-operation
// (modelled as a panic, which is recovered and converted into an error) -
// rolls the whole operation back, leaving the database exactly as it was
// before the call so a retry can converge on a clean state.
func (i *Installer) runInTransaction(ctx context.Context, op func() error) (err error) {
	i.opMu.Lock()
	defer i.opMu.Unlock()

	tx, err := i.dbPool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin module operation transaction: %w", err)
	}

	// Bind every database-backed sub-component to the operation transaction.
	prevLoader, prevSchema, prevState := i.loader, i.schemaManager, i.stateManager
	i.loader = NewLoader(i.discoverer, i.registry, tx)
	i.schemaManager = NewSchemaManager(tx)
	i.stateManager = NewStateManager(tx)
	i.txQuerier = tx

	committed := false
	// Convert a mid-operation crash (panic) into an error so that the deferred
	// rollback below runs and no partial state survives. Without the outer
	// transaction this would leave a half-installed module behind after a
	// process crash; with it, the crash has no durable effect.
	defer func() {
		if r := recover(); r != nil {
			committed = false
			err = fmt.Errorf("module operation crashed mid-flight (rolled back): %v", r)
		}
	}()
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
		i.txQuerier = nil
		i.loader, i.schemaManager, i.stateManager = prevLoader, prevSchema, prevState
	}()

	if opErr := op(); opErr != nil {
		return opErr
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit module operation: %w", err)
	}
	committed = true
	return nil
}

// rebuildRegistry deterministically reconstructs the model registry from its
// current snapshot. It is a no-op when no registry is configured, which keeps
// the installer usable by tests that do not load models.
func (i *Installer) rebuildRegistry() error {
	if i.registry == nil {
		return nil
	}
	return i.registry.Rebuild(i.registry.Snapshot())
}

// Install installs a module and its dependencies atomically: the module and
// every dependency it installs share one database transaction that is only
// committed when the whole operation succeeds.
func (i *Installer) Install(ctx context.Context, moduleName string) error {
	return i.runInTransaction(ctx, func() error {
		// Resolve dependencies
		dependencies, err := i.discoverer.ResolveDependencies(moduleName)
		if err != nil {
			return fmt.Errorf("failed to resolve dependencies: %w", err)
		}

		// Install dependencies first
		for _, dep := range dependencies {
			if dep == moduleName {
				continue // Skip the module itself
			}

			// Check state from database
			state, err := i.stateManager.GetState(ctx, dep)
			if err != nil {
				return fmt.Errorf("failed to get dependency state: %w", err)
			}
			if state != StateInstalled {
				if err := i.installModule(ctx, dep); err != nil {
					return fmt.Errorf("failed to install dependency %s: %w", dep, err)
				}
			}
		}

		// Install the module itself
		return i.installModule(ctx, moduleName)
	})
}

func (i *Installer) installModule(ctx context.Context, moduleName string) error {
	module, err := i.discoverer.GetModule(moduleName)
	if err != nil {
		return err
	}

	// Register module in database if not already registered
	if err := i.stateManager.RegisterModule(ctx, module); err != nil {
		return fmt.Errorf("failed to register module: %w", err)
	}

	// Check if already installed
	state, err := i.stateManager.GetState(ctx, moduleName)
	if err != nil {
		return fmt.Errorf("failed to get module state: %w", err)
	}
	if state == StateInstalled {
		return nil // Already installed
	}

	// Bootstrap models for this module (add to ir_model table with external IDs)
	// BEFORE its migrations run: a migration that joins ir_model for a model the
	// module introduces in the same install must find the row, otherwise the
	// join matches nothing and the migration silently does nothing (MAIL-002b:
	// mail migration 000004's base.group_user access rows for mail.activity).
	// This also needs to happen before loading data so model references resolve.
	if err := i.BootstrapModuleModels(ctx, moduleName); err != nil {
		return fmt.Errorf("failed to bootstrap module models: %w", err)
	}

	// Create database schema
	if err := i.createSchema(ctx, module); err != nil {
		return fmt.Errorf("failed to create schema: %w", err)
	}

	// Load module assets (views, data files)
	if err := i.loader.LoadModuleAssets(ctx, moduleName); err != nil {
		return fmt.Errorf("failed to load module assets: %w", err)
	}

	// Resolve view inheritance (compile-time merging)
	inheritanceMgr := NewViewInheritanceManager(i.q())
	if err := inheritanceMgr.ResolveInheritance(ctx); err != nil {
		return fmt.Errorf("failed to resolve view inheritance: %w", err)
	}

	// Run post-install hooks
	if err := i.postInstall(ctx, module); err != nil {
		return fmt.Errorf("post-install failed: %w", err)
	}

	// Rebuild the registry deterministically so the newly installed module is
	// reflected in a validated, sorted model graph.
	if err := i.rebuildRegistry(); err != nil {
		return fmt.Errorf("failed to rebuild registry: %w", err)
	}

	// Update module state in database
	if err := i.stateManager.SetState(ctx, moduleName, StateInstalled, module.Manifest.Version); err != nil {
		return fmt.Errorf("failed to set module state: %w", err)
	}

	module.State = "installed"

	return nil
}

func (i *Installer) createSchema(ctx context.Context, module *Module) error {
	return i.schemaManager.CreateSchema(ctx, module)
}

func (i *Installer) dropSchema(ctx context.Context, module *Module) error {
	return i.schemaManager.DropSchema(ctx, module)
}

func (i *Installer) postInstall(ctx context.Context, module *Module) error {
	return i.hookManager.RunPostInstall(ctx, module)
}

// Upgrade upgrades a module to a new version atomically.
// It runs any new migrations and updates module assets inside a single
// transaction; a failed migration, asset load, or hook rolls everything back
// so the module keeps its previous version and schema.
func (i *Installer) Upgrade(ctx context.Context, moduleName string) error {
	return i.runInTransaction(ctx, func() error {
		module, err := i.discoverer.GetModule(moduleName)
		if err != nil {
			return fmt.Errorf("module not found: %w", err)
		}

		// Check if module is installed
		state, err := i.stateManager.GetState(ctx, moduleName)
		if err != nil {
			return fmt.Errorf("failed to get module state: %w", err)
		}
		if state != StateInstalled && state != StateToUpgrade {
			return fmt.Errorf("module %s is not installed (state: %s)", moduleName, state)
		}

		// Get installed version
		installedVersion, err := i.stateManager.GetInstalledVersion(ctx, moduleName)
		if err != nil {
			return fmt.Errorf("failed to get installed version: %w", err)
		}

		manifestVersion := module.Manifest.Version

		// A module can gain a migration file without bumping its manifest
		// version. Treating "installed version == manifest version" as proof
		// that there is nothing to do would silently skip that migration, so
		// consult the applied-migration ledger first: if a migration is
		// unrecorded the module still has work to do even though its version
		// did not change.
		pendingMigrations, err := i.schemaManager.PendingMigrations(ctx, module)
		if err != nil {
			return fmt.Errorf("failed to inspect pending migrations: %w", err)
		}
		if installedVersion == manifestVersion && len(pendingMigrations) == 0 {
			return ErrAlreadyUpToDate
		}
		if installedVersion == manifestVersion {
			log.Warn().
				Str("module", moduleName).
				Int("pending_migrations", len(pendingMigrations)).
				Msg("applying migrations for an unchanged module version (migration added without a version bump)")
		}

		// Run pre-upgrade hooks
		if err := i.hookManager.RunPreUpgrade(ctx, module, installedVersion); err != nil {
			return fmt.Errorf("pre-upgrade hook failed: %w", err)
		}

		// Register the models this version defines (BootstrapModuleModels is
		// idempotent and only adds what ir_model lacks) before applying the new
		// migrations, so a migration that joins ir_model for a model added in
		// this upgrade finds the row rather than matching nothing.
		if err := i.BootstrapModuleModels(ctx, moduleName); err != nil {
			return fmt.Errorf("failed to bootstrap module models: %w", err)
		}

		// Apply any new migrations (schema.CreateSchema only applies unapplied migrations)
		if err := i.schemaManager.CreateSchema(ctx, module); err != nil {
			return fmt.Errorf("failed to apply migrations: %w", err)
		}

		// Reload module assets (views, data files)
		// This will update existing views and add new ones
		if err := i.loader.LoadModuleAssets(ctx, moduleName); err != nil {
			return fmt.Errorf("failed to reload module assets: %w", err)
		}

		// Resolve view inheritance again
		inheritanceMgr := NewViewInheritanceManager(i.q())
		if err := inheritanceMgr.ResolveInheritance(ctx); err != nil {
			return fmt.Errorf("failed to resolve view inheritance: %w", err)
		}

		// Run post-upgrade hooks
		if err := i.hookManager.RunPostUpgrade(ctx, module, installedVersion); err != nil {
			return fmt.Errorf("post-upgrade hook failed: %w", err)
		}

		// Rebuild the registry deterministically after the upgrade.
		if err := i.rebuildRegistry(); err != nil {
			return fmt.Errorf("failed to rebuild registry: %w", err)
		}

		// Update module state with new version
		if err := i.stateManager.SetState(ctx, moduleName, StateInstalled, manifestVersion); err != nil {
			return fmt.Errorf("failed to update module state: %w", err)
		}

		return nil
	})
}

// CheckForUpgrades checks all installed modules for available upgrades.
// Returns a list of modules that have new versions available.
//
// A module is reported when its manifest version moved forward OR when its
// migration ledger has an unrecorded migration even though the version did
// not move. The second case must be included here because Upgrade applies
// such a migration (a module can gain a migration file without a version
// bump); filtering on version inequality alone would make the no-argument
// upgrade path report nothing to do while the explicit-name path still
// applied the migration.
func (i *Installer) CheckForUpgrades(ctx context.Context) ([]ModuleUpgradeInfo, error) {
	// Get all installed modules
	installedModules, err := i.stateManager.ListInstalledModules(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list installed modules: %w", err)
	}

	var upgrades []ModuleUpgradeInfo

	for _, moduleName := range installedModules {
		// Get module from discoverer (has current manifest version)
		module, err := i.discoverer.GetModule(moduleName)
		if err != nil {
			continue // Module not found in filesystem, skip
		}

		// Get installed version
		installedVersion, err := i.stateManager.GetInstalledVersion(ctx, moduleName)
		if err != nil {
			continue
		}

		manifestVersion := module.Manifest.Version

		// Update latest_version in database
		if err := i.stateManager.UpdateLatestVersion(ctx, moduleName, manifestVersion); err != nil {
			continue
		}

		// Consult the migration ledger exactly as Upgrade does: a migration
		// recorded on disk but absent from ir_module_migration means the
		// module has work to do even when the version did not move.
		pendingMigrations, err := i.schemaManager.PendingMigrations(ctx, module)
		if err != nil {
			continue
		}

		versionUpgrade := installedVersion != manifestVersion && CompareVersions(manifestVersion, installedVersion) > 0
		migrationOnly := installedVersion == manifestVersion && len(pendingMigrations) > 0
		if versionUpgrade || migrationOnly {
			upgrades = append(upgrades, ModuleUpgradeInfo{
				Name:             moduleName,
				InstalledVersion: installedVersion,
				LatestVersion:    manifestVersion,
			})
		}
	}

	return upgrades, nil
}

// UpgradeAll upgrades all modules that have new versions available
func (i *Installer) UpgradeAll(ctx context.Context) ([]string, error) {
	upgrades, err := i.CheckForUpgrades(ctx)
	if err != nil {
		return nil, err
	}

	var upgraded []string
	for _, info := range upgrades {
		if err := i.Upgrade(ctx, info.Name); err != nil {
			if errors.Is(err, ErrAlreadyUpToDate) {
				continue
			}
			return upgraded, fmt.Errorf("failed to upgrade %s: %w", info.Name, err)
		}
		upgraded = append(upgraded, info.Name)
	}

	return upgraded, nil
}

// Uninstall uninstalls a module atomically: data removal, schema drops, and
// the state transition share one transaction. A failure at any step rolls
// everything back so the module remains fully installed and can be uninstalled
// again after the failure is fixed.
func (i *Installer) Uninstall(ctx context.Context, moduleName string) error {
	return i.runInTransaction(ctx, func() error {
		module, err := i.discoverer.GetModule(moduleName)
		if err != nil {
			return err
		}

		// Check state from database
		state, err := i.stateManager.GetState(ctx, moduleName)
		if err != nil {
			return fmt.Errorf("failed to get module state: %w", err)
		}
		if state != StateInstalled {
			return nil // Not installed
		}

		// Check for dependent modules (from database)
		dependents, err := i.findDependents(ctx, moduleName)
		if err != nil {
			return fmt.Errorf("failed to find dependents: %w", err)
		}
		if len(dependents) > 0 {
			return fmt.Errorf("cannot uninstall module %s: it is required by %v", moduleName, dependents)
		}

		// Run pre-uninstall hooks
		if err := i.hookManager.RunPreUninstall(ctx, module); err != nil {
			return fmt.Errorf("pre-uninstall failed: %w", err)
		}

		// Remove module data (menus, actions, access rights, etc.) before dropping schema
		if err := i.removeModuleData(ctx, moduleName); err != nil {
			return fmt.Errorf("failed to remove module data: %w", err)
		}

		// Remove schema (drop tables created by the module)
		if err := i.dropSchema(ctx, module); err != nil {
			return fmt.Errorf("failed to drop schema: %w", err)
		}

		// Rebuild the registry deterministically after the uninstall.
		if err := i.rebuildRegistry(); err != nil {
			return fmt.Errorf("failed to rebuild registry: %w", err)
		}

		// Update module state in database
		if err := i.stateManager.SetState(ctx, moduleName, StateUninstalled, module.Manifest.Version); err != nil {
			return fmt.Errorf("failed to set module state: %w", err)
		}

		module.State = "uninstalled"

		return nil
	})
}

// removeModuleData removes all data associated with a module from system tables.
// This includes menus, actions, access rights, record rules, and model entries.
func (i *Installer) removeModuleData(ctx context.Context, moduleName string) error {
	// Models are named like "product.product", "product.category", etc.
	modulePrefix := moduleName + ".%"

	// Start a transaction for atomic data cleanup. When invoked from
	// Uninstall this joins the operation's transaction as a savepoint, keeping
	// the whole uninstall atomic.
	tx, err := i.q().Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// Helper to check if a table exists in the database
	tableExists := func(tableName string) bool {
		var exists bool
		err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = $1
			)
		`, tableName).Scan(&exists)
		return err == nil && exists
	}

	// 1. Remove menus that reference module's models (via window actions)
	_, err = tx.Exec(ctx, `
		DELETE FROM ir_ui_menu
		WHERE action IN (
			SELECT 'ir.actions.act_window,' || id FROM ir_actions_act_window
			WHERE res_model LIKE $1
		)
	`, modulePrefix)
	if err != nil {
		return fmt.Errorf("failed to remove menus: %w", err)
	}

	// 1b. Remove the menus the module owns by external ID, together with their
	// descendant subtree. Step 1 only catches menus tied to the module's window
	// actions, so a root menu (which has no action) and every action-less
	// submenu would otherwise survive uninstall and accumulate as duplicates on
	// each reinstall. This mirrors Odoo's ir.model.data._module_data_uninstall,
	// which removes a module's records through their ir_model_data rows and
	// lets child menus follow their parent. It must run before step 10 clears
	// the module's ir_model_data rows, because those rows are the ownership
	// evidence.
	_, err = tx.Exec(ctx, `
		WITH RECURSIVE module_menus AS (
			SELECT m.id
			FROM ir_ui_menu m
			JOIN ir_model_data d ON d.model = 'ir.ui.menu' AND d.res_id = m.id
			WHERE d.module = $1
			UNION
			SELECT c.id
			FROM ir_ui_menu c
			JOIN module_menus p ON c.parent_id = p.id
		)
		DELETE FROM ir_ui_menu WHERE id IN (SELECT id FROM module_menus)
	`, moduleName)
	if err != nil {
		return fmt.Errorf("failed to remove module menus: %w", err)
	}

	// 2. Remove window actions for module's models
	_, err = tx.Exec(ctx, `
		DELETE FROM ir_actions_act_window
		WHERE res_model LIKE $1
	`, modulePrefix)
	if err != nil {
		return fmt.Errorf("failed to remove window actions: %w", err)
	}

	// 2b. Remove server actions for module's models (if table exists)
	if tableExists("ir_actions_server") {
		_, err = tx.Exec(ctx, `
			DELETE FROM ir_actions_server
			WHERE model_name LIKE $1
		`, modulePrefix)
		if err != nil {
			return fmt.Errorf("failed to remove server actions: %w", err)
		}
	}

	// 2c. Remove URL actions (typically not model-specific, but clean up anyway if table exists)
	// URL actions are generally global, skip for now

	// 3. Remove access rights for module's models
	_, err = tx.Exec(ctx, `
		DELETE FROM ir_model_access
		WHERE model_id IN (
			SELECT id FROM ir_model WHERE model LIKE $1
		)
	`, modulePrefix)
	if err != nil {
		return fmt.Errorf("failed to remove access rights: %w", err)
	}

	// 4. Remove field access rights for module's models (if table exists)
	if tableExists("ir_model_fields_access") {
		_, err = tx.Exec(ctx, `
			DELETE FROM ir_model_fields_access
			WHERE model_id IN (
				SELECT id FROM ir_model WHERE model LIKE $1
			)
		`, modulePrefix)
		if err != nil {
			return fmt.Errorf("failed to remove field access rights: %w", err)
		}
	}

	// 5. Remove record rules for module's models
	_, err = tx.Exec(ctx, `
		DELETE FROM ir_rule
		WHERE model_id IN (
			SELECT id FROM ir_model WHERE model LIKE $1
		)
	`, modulePrefix)
	if err != nil {
		return fmt.Errorf("failed to remove record rules: %w", err)
	}

	// 6. Remove field definitions for module's models
	_, err = tx.Exec(ctx, `
		DELETE FROM ir_model_fields
		WHERE model_id IN (
			SELECT id FROM ir_model WHERE model LIKE $1
		)
	`, modulePrefix)
	if err != nil {
		return fmt.Errorf("failed to remove field definitions: %w", err)
	}

	// 7. Remove model entries from ir_model
	_, err = tx.Exec(ctx, `
		DELETE FROM ir_model WHERE model LIKE $1
	`, modulePrefix)
	if err != nil {
		return fmt.Errorf("failed to remove model entries: %w", err)
	}

	// 8. Remove views for module's models (if table exists)
	if tableExists("ir_ui_view") {
		_, err = tx.Exec(ctx, `
			DELETE FROM ir_ui_view WHERE model LIKE $1
		`, modulePrefix)
		if err != nil {
			return fmt.Errorf("failed to remove views: %w", err)
		}

		// 8b. Remove every view the module owns by external ID, together with
		// any view inheriting from it. Step 8 only catches views whose model is
		// named after the module (accounting.%, inventory.%), so a module that
		// extends a core model (accounting's account.journal list, inventory's
		// stock.warehouse list) left its views behind when their ir_model_data
		// rows were cleared in step 10; each reinstall then inserted another
		// copy and a query that resolves a view by name could serve the stale
		// row. This mirrors Odoo's ir.model.data._module_data_uninstall, and
		// must run before step 10 because those rows are the ownership
		// evidence.
		_, err = tx.Exec(ctx, `
			WITH RECURSIVE module_views AS (
				SELECT v.id
				FROM ir_ui_view v
				JOIN ir_model_data d ON d.model = 'ir.ui.view' AND d.res_id = v.id
				WHERE d.module = $1
				UNION
				SELECT c.id
				FROM ir_ui_view c
				JOIN module_views p ON c.inherit_id = p.id
			)
			DELETE FROM ir_ui_view WHERE id IN (SELECT id FROM module_views)
		`, moduleName)
		if err != nil {
			return fmt.Errorf("failed to remove module views: %w", err)
		}
	}

	// 9. Remove translations for module (if table exists)
	if tableExists("ir_translation") {
		_, err = tx.Exec(ctx, `
			DELETE FROM ir_translation WHERE name LIKE $1
		`, modulePrefix)
		if err != nil {
			return fmt.Errorf("failed to remove translations: %w", err)
		}
	}

	// 10. Remove the module's external-ID registry entries. Every XML/CSV data
	// record, model bootstrap, and system-table row created by the module is
	// tracked in ir_model_data; Odoo drops all ir.model.data records owned by a
	// module on uninstall. Leaving them behind would orphan external IDs across
	// reinstall/upgrade cycles (the loader would then treat a stale ID as an
	// already-loaded record of the old row).
	_, err = tx.Exec(ctx, `
		DELETE FROM ir_model_data WHERE module = $1
	`, moduleName)
	if err != nil {
		return fmt.Errorf("failed to remove external IDs: %w", err)
	}

	// Commit transaction
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit data removal: %w", err)
	}

	return nil
}

func (i *Installer) findDependents(ctx context.Context, moduleName string) ([]string, error) {
	var dependents []string

	// Get list of installed modules from database
	installedModules, err := i.stateManager.ListInstalledModules(ctx)
	if err != nil {
		return nil, err
	}

	// Check each installed module's dependencies
	for _, installedName := range installedModules {
		if installedName == moduleName {
			continue // Skip the module itself
		}

		module, err := i.discoverer.GetModule(installedName)
		if err != nil {
			continue // Module not discovered, skip
		}

		// Check if this module depends on the module we're trying to uninstall
		for _, dep := range module.Manifest.Depends {
			if dep == moduleName {
				dependents = append(dependents, installedName)
				break
			}
		}
	}

	return dependents, nil
}

func (i *Installer) preUninstall(ctx context.Context, module *Module) error {
	return i.hookManager.RunPreUninstall(ctx, module)
}

// BootstrapModuleModels bootstraps models for a module into the ir_model table
func (i *Installer) BootstrapModuleModels(ctx context.Context, moduleName string) error {
	if i.registry == nil {
		return nil // No registry available, skip bootstrapping
	}

	// Get all registered models
	allModels := i.registry.List()

	// Filter models that belong to this module
	// Models are typically named like "module.model" (e.g., "product.product")
	moduleModels := []string{}
	for _, modelName := range allModels {
		// Check if model belongs to this module
		// Models are named like "product.product", "product.category", etc.
		if len(modelName) > len(moduleName)+1 && modelName[:len(moduleName)+1] == moduleName+"." {
			moduleModels = append(moduleModels, modelName)
		}
	}

	// Bootstrap each model
	for _, modelName := range moduleModels {
		model, ok := i.registry.Get(modelName)
		if !ok {
			continue
		}

		// Register the model in ir_model. This must be idempotent and safe to
		// run before migrations on install and on every upgrade. An existing
		// row keeps its name (ON CONFLICT (model) only bumps write_date):
		// ir_model.name is unique, so renaming an existing row to the registry
		// description could collide, and a previous install may already have
		// recorded a display name for this model.
		//
		// For a new row whose registry description is already used by another
		// model, keep that existing row's name and register this model under
		// its technical name instead of failing on ir_model's unique name
		// index. godo's mail.activity and crm.activity both describe themselves
		// as "Activities"; the reference distinguishes them as "Activity" and
		// "Activities", which godo's registry does not record.
		var modelID int
		err := i.q().QueryRow(ctx, `
			INSERT INTO ir_model (model, name, state, create_date, write_date)
			SELECT $1::VARCHAR,
			       CASE WHEN EXISTS (SELECT 1 FROM ir_model WHERE name = $2::VARCHAR)
			            THEN $1::VARCHAR
			            ELSE $2::VARCHAR
			       END,
			       'manual', NOW(), NOW()
			ON CONFLICT (model) DO UPDATE SET write_date = NOW()
			RETURNING id
		`, modelName, model.Description()).Scan(&modelID)

		if err != nil {
			return fmt.Errorf("failed to bootstrap model %s: %w", modelName, err)
		}

		// Create external ID for the model (e.g., "model_crm_lead" for "crm.lead")
		// The external ID format follows Odoo convention: model_<model_name_with_underscores>
		externalID := "model_" + strings.ReplaceAll(modelName, ".", "_")
		_, err = i.q().Exec(ctx, `
			INSERT INTO ir_model_data (module, name, model, res_id, create_date)
			VALUES ($1, $2, 'ir.model', $3, NOW())
			ON CONFLICT (module, name) DO UPDATE SET res_id = $3
		`, moduleName, externalID, modelID)

		if err != nil {
			return fmt.Errorf("failed to create external ID for model %s: %w", modelName, err)
		}
	}

	return nil
}
