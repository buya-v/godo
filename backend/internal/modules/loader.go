package modules

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/i18n"
	"github.com/buya-v/godo/internal/orm/registry"
)

// Loader is responsible for loading a module's non-Go assets, such as
// view definitions (XML) and data files (CSV, XML), into the database.
// Go components (models, controllers) are registered at application startup
// using init() functions, not through this loader.
type Loader struct {
	discoverer        *Discoverer
	registry          *registry.Registry
	viewLoader        *ViewLoader
	dataLoader        *DataLoader
	translationLoader *i18n.Loader
}

// NewLoader creates a new module loader.
func NewLoader(discoverer *Discoverer, registry *registry.Registry, dbPool db.Querier) *Loader {
	return &Loader{
		discoverer:        discoverer,
		registry:          registry,
		viewLoader:        NewViewLoader(dbPool),
		dataLoader:        NewDataLoader(dbPool, registry),
		translationLoader: i18n.NewLoader(dbPool),
	}
}

// LoadModuleAssets loads all of a module's non-Go assets (views, data, translations).
func (l *Loader) LoadModuleAssets(ctx context.Context, moduleName string) error {
	module, err := l.discoverer.GetModule(moduleName)
	if err != nil {
		return err
	}

	if err := l.loadViews(ctx, module); err != nil {
		return fmt.Errorf("failed to load views: %w", err)
	}

	if err := l.loadData(ctx, module); err != nil {
		return fmt.Errorf("failed to load data: %w", err)
	}

	if err := l.loadTranslations(ctx, module); err != nil {
		return fmt.Errorf("failed to load translations: %w", err)
	}

	return nil
}

func (l *Loader) loadViews(ctx context.Context, module *Module) error {
	return l.viewLoader.LoadViews(ctx, module)
}

func (l *Loader) loadData(ctx context.Context, module *Module) error {
	return l.dataLoader.LoadData(ctx, module)
}

func (l *Loader) loadTranslations(ctx context.Context, module *Module) error {
	return l.translationLoader.LoadModuleTranslations(ctx, module.Path, module.Name)
}
