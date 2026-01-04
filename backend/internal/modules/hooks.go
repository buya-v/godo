package modules

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"plugin"
	"reflect"
	"strings"
)

// HookManager handles module post-install and pre-uninstall hooks
type HookManager struct{}

// NewHookManager creates a new hook manager
func NewHookManager() *HookManager {
	return &HookManager{}
}

// PostInstallHook is the interface that modules can implement for post-install hooks
type PostInstallHook interface {
	PostInstall(ctx context.Context) error
}

// PreUninstallHook is the interface that modules can implement for pre-uninstall hooks
type PreUninstallHook interface {
	PreUninstall(ctx context.Context) error
}

// PreUpgradeHook is the interface for pre-upgrade hooks
type PreUpgradeHook interface {
	PreUpgrade(ctx context.Context, fromVersion string) error
}

// PostUpgradeHook is the interface for post-upgrade hooks
type PostUpgradeHook interface {
	PostUpgrade(ctx context.Context, fromVersion string) error
}

// RunPostInstall runs post-install hooks for a module
func (hm *HookManager) RunPostInstall(ctx context.Context, module *Module) error {
	// Try to find and call a PostInstall function in the module's Go code
	// Since Go doesn't support dynamic loading of Go code at runtime,
	// we'll use a convention-based approach:
	// 1. Modules can define a PostInstall function in their main package
	// 2. This function should be registered during module discovery
	// 3. For now, we'll look for a post_install.go file and try to call it
	
	// Check if module has a post_install.go file
	postInstallPath := filepath.Join(module.Path, "post_install.go")
	if _, err := os.Stat(postInstallPath); os.IsNotExist(err) {
		// No post-install hook - that's fine
		return nil
	}

	// For Go modules, we can't dynamically load and execute Go code at runtime
	// without using plugins (which have limitations). Instead, we'll use a
	// registration system where modules register their hooks during init().
	// This is handled by the module's base.go file calling a registration function.
	
	// For now, we'll use a simpler approach: look for a hook registration
	// The actual hook execution will be handled by the module system during
	// application startup when modules are loaded.
	
	// Check if there's a hook registration in the module
	hookFunc := getPostInstallHook(module.Name)
	if hookFunc != nil {
		return hookFunc(ctx)
	}

	return nil
}

// RunPreUninstall runs pre-uninstall hooks for a module
func (hm *HookManager) RunPreUninstall(ctx context.Context, module *Module) error {
	hookFunc := getPreUninstallHook(module.Name)
	if hookFunc != nil {
		return hookFunc(ctx)
	}
	return nil
}

// RunPreUpgrade runs pre-upgrade hooks for a module
func (hm *HookManager) RunPreUpgrade(ctx context.Context, module *Module, fromVersion string) error {
	hookFunc := getPreUpgradeHook(module.Name)
	if hookFunc != nil {
		return hookFunc(ctx, fromVersion)
	}
	return nil
}

// RunPostUpgrade runs post-upgrade hooks for a module
func (hm *HookManager) RunPostUpgrade(ctx context.Context, module *Module, fromVersion string) error {
	hookFunc := getPostUpgradeHook(module.Name)
	if hookFunc != nil {
		return hookFunc(ctx, fromVersion)
	}
	return nil
}

// Hook registry (populated by modules during init)
var postInstallHooks = make(map[string]func(context.Context) error)
var preUninstallHooks = make(map[string]func(context.Context) error)
var preUpgradeHooks = make(map[string]func(context.Context, string) error)
var postUpgradeHooks = make(map[string]func(context.Context, string) error)

// RegisterPostInstallHook registers a post-install hook for a module
func RegisterPostInstallHook(moduleName string, hook func(context.Context) error) {
	postInstallHooks[moduleName] = hook
}

// RegisterPreUninstallHook registers a pre-uninstall hook for a module
func RegisterPreUninstallHook(moduleName string, hook func(context.Context) error) {
	preUninstallHooks[moduleName] = hook
}

func getPostInstallHook(moduleName string) func(context.Context) error {
	return postInstallHooks[moduleName]
}

func getPreUninstallHook(moduleName string) func(context.Context) error {
	return preUninstallHooks[moduleName]
}

func getPreUpgradeHook(moduleName string) func(context.Context, string) error {
	return preUpgradeHooks[moduleName]
}

func getPostUpgradeHook(moduleName string) func(context.Context, string) error {
	return postUpgradeHooks[moduleName]
}

// RegisterPreUpgradeHook registers a pre-upgrade hook for a module
func RegisterPreUpgradeHook(moduleName string, hook func(context.Context, string) error) {
	preUpgradeHooks[moduleName] = hook
}

// RegisterPostUpgradeHook registers a post-upgrade hook for a module
func RegisterPostUpgradeHook(moduleName string, hook func(context.Context, string) error) {
	postUpgradeHooks[moduleName] = hook
}

// LoadPluginHook attempts to load a hook from a Go plugin (experimental)
// Note: Go plugins have limitations and may not work in all environments
func LoadPluginHook(modulePath string, hookName string) (interface{}, error) {
	// Look for .so file (compiled plugin)
	pluginPath := filepath.Join(modulePath, hookName+".so")
	if _, err := os.Stat(pluginPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("plugin not found: %s", pluginPath)
	}

	// Load plugin
	p, err := plugin.Open(pluginPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open plugin: %w", err)
	}

	// Look for hook symbol
	symbol, err := p.Lookup(strings.Title(hookName))
	if err != nil {
		return nil, fmt.Errorf("hook symbol not found: %w", err)
	}

	return symbol, nil
}

// CallHook calls a hook function using reflection
func CallHook(hook interface{}, ctx context.Context) error {
	hookValue := reflect.ValueOf(hook)
	if hookValue.Kind() != reflect.Func {
		return fmt.Errorf("hook is not a function")
	}

	// Check function signature: func(context.Context) error
	if hookValue.Type().NumIn() != 1 || hookValue.Type().NumOut() != 1 {
		return fmt.Errorf("hook has wrong signature, expected func(context.Context) error")
	}

	// Call the hook
	results := hookValue.Call([]reflect.Value{reflect.ValueOf(ctx)})
	
	// Check for error
	if len(results) > 0 && !results[0].IsNil() {
		if err, ok := results[0].Interface().(error); ok {
			return err
		}
	}

	return nil
}

