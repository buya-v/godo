package modules

import (
	"context"
	"fmt"

	"godo/internal/db"
	"godo/internal/orm/registry"
)

// Installer handles module installation
type Installer struct {
	discoverer    *Discoverer
	loader        *Loader
	dbPool        *db.Pool
	schemaManager *SchemaManager
	hookManager   *HookManager
	stateManager  *StateManager
	registry      *registry.Registry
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

// Install installs a module and its dependencies
func (i *Installer) Install(ctx context.Context, moduleName string) error {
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

	// Create database schema
	if err := i.createSchema(ctx, module); err != nil {
		return fmt.Errorf("failed to create schema: %w", err)
	}

	// Load module assets (views, data files)
	if err := i.loader.LoadModuleAssets(ctx, moduleName); err != nil {
		return fmt.Errorf("failed to load module assets: %w", err)
	}

	// Resolve view inheritance (compile-time merging)
	inheritanceMgr := NewViewInheritanceManager(i.dbPool)
	if err := inheritanceMgr.ResolveInheritance(ctx); err != nil {
		return fmt.Errorf("failed to resolve view inheritance: %w", err)
	}

	// Run post-install hooks
	if err := i.postInstall(ctx, module); err != nil {
		return fmt.Errorf("post-install failed: %w", err)
	}

	// Bootstrap models for this module (add to ir_model table)
	// This needs to be done after installation so models are available for use
	if err := i.BootstrapModuleModels(ctx, moduleName); err != nil {
		return fmt.Errorf("failed to bootstrap module models: %w", err)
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

// Uninstall uninstalls a module
func (i *Installer) Uninstall(ctx context.Context, moduleName string) error {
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

	// Remove schema (drop tables created by the module)
	if err := i.dropSchema(ctx, module); err != nil {
		return fmt.Errorf("failed to drop schema: %w", err)
	}

	// Remove data (optional, based on policy)
	// TODO: Implement data removal associated with the module

	// Update module state in database
	if err := i.stateManager.SetState(ctx, moduleName, StateUninstalled, module.Manifest.Version); err != nil {
		return fmt.Errorf("failed to set module state: %w", err)
	}

	module.State = "uninstalled"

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

		// Insert model into ir_model table if it doesn't exist
		// Use ON CONFLICT to avoid duplicate key errors
		_, err := i.dbPool.Exec(ctx, `
			INSERT INTO ir_model (model, name, state, created_at, updated_at)
			VALUES ($1::VARCHAR, $2::VARCHAR, 'manual', NOW(), NOW())
			ON CONFLICT (model) DO NOTHING
		`, modelName, model.Description())

		if err != nil {
			return fmt.Errorf("failed to bootstrap model %s: %w", modelName, err)
		}
	}

	return nil
}
