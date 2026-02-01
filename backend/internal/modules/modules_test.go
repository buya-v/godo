package modules_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"

	// Import the base module to trigger its init() function
	_ "github.com/buya-v/godo/modules/base"
)

func TestModuleDiscovery(t *testing.T) {
	t.Parallel()
	// Create a temporary directory for modules
	tempDir, err := os.MkdirTemp("", "godo_modules_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// Create a dummy module inside the temporary directory
	baseModulePath := filepath.Join(tempDir, "base")
	if err := os.MkdirAll(baseModulePath, 0755); err != nil {
		t.Fatalf("Failed to create base module dir: %v", err)
	}

	manifestContent := []byte(`{
		"name": "Base",
		"version": "1.0",
		"description": "The base module.",
		"depends": [],
		"data": [],
		"auto_install": true
	}`)
	manifestPath := filepath.Join(baseModulePath, "__manifest__.json")
	if err := os.WriteFile(manifestPath, manifestContent, 0644); err != nil {
		t.Fatalf("Failed to write manifest: %v", err)
	}

	// Discover modules
	discoverer := modules.NewDiscoverer(tempDir)
	if err := discoverer.Discover(); err != nil {
		t.Fatalf("Failed to discover modules: %v", err)
	}

	// Assertions
	discoveredModules := discoverer.ListModules()
	if len(discoveredModules) != 1 {
		t.Fatalf("Expected 1 module, got %d", len(discoveredModules))
	}

	mod := discoveredModules[0]
	if mod.Name != "base" {
		t.Errorf("Expected module name 'base', got '%s'", mod.Name)
	}
	if mod.Manifest.Name != "Base" {
		t.Errorf("Expected manifest name 'Base', got '%s'", mod.Manifest.Name)
	}
	if mod.Path != baseModulePath {
		t.Errorf("Expected module path '%s', got '%s'", baseModulePath, mod.Path)
	}
}

func TestModelRegistrationViaInit(t *testing.T) {
	t.Parallel()
	// The blank import above `_ "github.com/buya-v/godo/modules/base"`
	// should have triggered the init() functions in the base module's models package,
	// registering the models with the global registry.

	reg := registry.GetRegistry()

	// Assert that some core models are registered
	expectedModels := []string{"res.users", "ir.model", "res.partner", "res.company", "res.groups", "ir.model.access", "ir.rule"}

	for _, modelName := range expectedModels {
		_, ok := reg.Get(modelName)
		if !ok {
			t.Errorf("Model '%s' was not registered by init() function", modelName)
		}
	}

	// Verify the count
	if reg.Count() < len(expectedModels) {
		t.Errorf("Expected at least %d models to be registered, got %d", len(expectedModels), reg.Count())
	}
}

func TestModuleInstallerBasic(t *testing.T) {
	// This test will verify that the installer can be instantiated and basic install logic can be called.
	// Full installation (schema, data) would require a database connection.

	tempDir, err := os.MkdirTemp("", "godo_installer_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// Create a dummy module inside the temporary directory
	baseModulePath := filepath.Join(tempDir, "test_module")
	if err := os.MkdirAll(baseModulePath, 0755); err != nil {
		t.Fatalf("Failed to create test module dir: %v", err)
	}

	manifestContent := []byte(`{
		"name": "Test Module",
		"version": "1.0",
		"description": "A test module.",
		"depends": [],
		"data": [],
		"auto_install": false
	}`)
	manifestPath := filepath.Join(baseModulePath, "__manifest__.json")
	if err := os.WriteFile(manifestPath, manifestContent, 0644); err != nil {
		t.Fatalf("Failed to write manifest: %v", err)
	}

	discoverer := modules.NewDiscoverer(tempDir)
	if err := discoverer.Discover(); err != nil {
		t.Fatalf("Failed to discover modules: %v", err)
	}

	reg := registry.GetRegistry()
	// Get a real database pool for the installer since it uses StateManager
	dbPool := testutil.SharedTestDB(t)

	ctx := context.Background()

	// Clean up any existing module state from previous test runs
	_, _ = dbPool.Exec(ctx, `DELETE FROM ir_module_module WHERE name = 'test_module'`)

	moduleLoader := modules.NewLoader(discoverer, reg, dbPool)

	moduleInstaller := modules.NewInstaller(discoverer, moduleLoader, dbPool, reg)
	// Test installation of a non-existent module
	err = moduleInstaller.Install(ctx, "non_existent_module")
	if err == nil {
		t.Error("Expected error for non-existent module, got nil")
	}

	// Test basic installation for the discovered module
	err = moduleInstaller.Install(ctx, "test_module")
	if err != nil {
		t.Fatalf("Failed to install test_module: %v", err)
	}

	// Verify module state (this is a mock state, real state should be from DB)
	mod, err := discoverer.GetModule("test_module")
	if err != nil {
		t.Fatalf("Test module not found after install attempt: %v", err)
	}
	if mod.State != "installed" {
		t.Errorf("Expected module state 'installed', got '%s'", mod.State)
	}
}
