package modules

import (
	"context"
	"fmt"
)

// Installer handles module installation
type Installer struct {
	discoverer *Discoverer
	loader     *Loader
	db         interface{} // Database connection
}

// NewInstaller creates a new module installer
func NewInstaller(discoverer *Discoverer, loader *Loader, db interface{}) *Installer {
	return &Installer{
		discoverer: discoverer,
		loader:     loader,
		db:         db,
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
		
		module, err := i.discoverer.GetModule(dep)
		if err != nil {
			return err
		}
		
		if module.State != "installed" {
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

	if module.State == "installed" {
		return nil // Already installed
	}

	// Create database schema
	if err := i.createSchema(ctx, module); err != nil {
		return fmt.Errorf("failed to create schema: %w", err)
	}

	// Load module components
	if err := i.loader.LoadModule(ctx, moduleName); err != nil {
		return fmt.Errorf("failed to load module: %w", err)
	}

	// Load data
	if err := i.loadData(ctx, module); err != nil {
		return fmt.Errorf("failed to load data: %w", err)
	}

	// Run post-install hooks
	if err := i.postInstall(ctx, module); err != nil {
		return fmt.Errorf("post-install failed: %w", err)
	}

	// Update module state
	module.State = "installed"

	return nil
}

func (i *Installer) createSchema(ctx context.Context, module *Module) error {
	// TODO: Implement schema creation
	// - Read model definitions
	// - Create tables
	// - Create indexes
	// - Create constraints
	_ = ctx
	_ = module
	return nil
}

func (i *Installer) loadData(ctx context.Context, module *Module) error {
	// TODO: Implement data loading
	// - Parse data files
	// - Insert records
	_ = ctx
	_ = module
	return nil
}

func (i *Installer) postInstall(ctx context.Context, module *Module) error {
	// TODO: Implement post-install hooks
	_ = ctx
	_ = module
	return nil
}

// Uninstall uninstalls a module
func (i *Installer) Uninstall(ctx context.Context, moduleName string) error {
	module, err := i.discoverer.GetModule(moduleName)
	if err != nil {
		return err
	}

	if module.State != "installed" {
		return nil // Not installed
	}

	// Check for dependent modules
	dependents := i.findDependents(moduleName)
	if len(dependents) > 0 {
		return fmt.Errorf("cannot uninstall module %s: it is required by %v", moduleName, dependents)
	}

	// Run pre-uninstall hooks
	if err := i.preUninstall(ctx, module); err != nil {
		return fmt.Errorf("pre-uninstall failed: %w", err)
	}

	// Remove data (optional, based on policy)
	// TODO: Implement data removal

	// Remove schema (optional, based on policy)
	// TODO: Implement schema removal

	// Update module state
	module.State = "uninstalled"

	return nil
}

func (i *Installer) findDependents(moduleName string) []string {
	var dependents []string
	
	for _, module := range i.discoverer.ListModules() {
		if module.State != "installed" {
			continue
		}
		
		for _, dep := range module.Manifest.Depends {
			if dep == moduleName {
				dependents = append(dependents, module.Name)
				break
			}
		}
	}
	
	return dependents
}

func (i *Installer) preUninstall(ctx context.Context, module *Module) error {
	// TODO: Implement pre-uninstall hooks
	_ = ctx
	_ = module
	return nil
}

