package modules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNewDiscoverer(t *testing.T) {
	d := NewDiscoverer("/some/path")
	if d == nil {
		t.Fatal("expected non-nil discoverer")
	}
	if d.modulePath != "/some/path" {
		t.Errorf("expected modulePath '/some/path', got '%s'", d.modulePath)
	}
	if d.modules == nil {
		t.Error("expected modules map to be initialized")
	}
}

func TestDiscoverer_GetModule_NotFound(t *testing.T) {
	d := NewDiscoverer("/tmp")
	_, err := d.GetModule("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent module")
	}
}

func TestDiscoverer_ListModules_Empty(t *testing.T) {
	d := NewDiscoverer("/tmp")
	modules := d.ListModules()
	if len(modules) != 0 {
		t.Errorf("expected 0 modules, got %d", len(modules))
	}
}

func TestDiscoverer_ListModules_WithModules(t *testing.T) {
	d := NewDiscoverer("/tmp")
	d.modules["mod1"] = &Module{Name: "mod1"}
	d.modules["mod2"] = &Module{Name: "mod2"}

	modules := d.ListModules()
	if len(modules) != 2 {
		t.Errorf("expected 2 modules, got %d", len(modules))
	}
}

func TestDiscoverer_GetModule_Found(t *testing.T) {
	d := NewDiscoverer("/tmp")
	d.modules["testmod"] = &Module{
		Name:  "testmod",
		Path:  "/tmp/testmod",
		State: "installed",
	}

	mod, err := d.GetModule("testmod")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mod.Name != "testmod" {
		t.Errorf("expected name 'testmod', got '%s'", mod.Name)
	}
}

func TestDiscoverer_ResolveDependencies_NoDeps(t *testing.T) {
	d := NewDiscoverer("/tmp")
	d.modules["base"] = &Module{
		Name:     "base",
		Manifest: &Manifest{Depends: []string{}},
	}

	deps, err := d.ResolveDependencies("base")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(deps) != 1 || deps[0] != "base" {
		t.Errorf("expected ['base'], got %v", deps)
	}
}

func TestDiscoverer_ResolveDependencies_WithDeps(t *testing.T) {
	d := NewDiscoverer("/tmp")
	d.modules["base"] = &Module{
		Name:     "base",
		Manifest: &Manifest{Depends: []string{}},
	}
	d.modules["crm"] = &Module{
		Name:     "crm",
		Manifest: &Manifest{Depends: []string{"base"}},
	}
	d.modules["sales"] = &Module{
		Name:     "sales",
		Manifest: &Manifest{Depends: []string{"crm"}},
	}

	deps, err := d.ResolveDependencies("sales")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(deps) != 3 {
		t.Errorf("expected 3 deps, got %d: %v", len(deps), deps)
	}
	// Should be in order: base, crm, sales
	if deps[0] != "base" {
		t.Errorf("expected first dep to be 'base', got '%s'", deps[0])
	}
	if deps[1] != "crm" {
		t.Errorf("expected second dep to be 'crm', got '%s'", deps[1])
	}
	if deps[2] != "sales" {
		t.Errorf("expected third dep to be 'sales', got '%s'", deps[2])
	}
}

func TestDiscoverer_ResolveDependencies_MissingDep(t *testing.T) {
	d := NewDiscoverer("/tmp")
	d.modules["crm"] = &Module{
		Name:     "crm",
		Manifest: &Manifest{Depends: []string{"base"}},
	}
	// base module is missing

	_, err := d.ResolveDependencies("crm")
	if err == nil {
		t.Error("expected error for missing dependency")
	}
}

func TestDiscoverer_ResolveDependencies_ModuleNotFound(t *testing.T) {
	d := NewDiscoverer("/tmp")
	_, err := d.ResolveDependencies("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent module")
	}
}

func TestDiscoverer_DetectCircularDependencies_NoCircle(t *testing.T) {
	d := NewDiscoverer("/tmp")
	d.modules["base"] = &Module{
		Name:     "base",
		Manifest: &Manifest{Depends: []string{}},
	}
	d.modules["crm"] = &Module{
		Name:     "crm",
		Manifest: &Manifest{Depends: []string{"base"}},
	}

	err := d.DetectCircularDependencies()
	if err != nil {
		t.Errorf("unexpected circular dependency error: %v", err)
	}
}

func TestDiscoverer_DetectCircularDependencies_WithCircle(t *testing.T) {
	d := NewDiscoverer("/tmp")
	d.modules["mod1"] = &Module{
		Name:     "mod1",
		Manifest: &Manifest{Depends: []string{"mod2"}},
	}
	d.modules["mod2"] = &Module{
		Name:     "mod2",
		Manifest: &Manifest{Depends: []string{"mod1"}},
	}

	err := d.DetectCircularDependencies()
	if err == nil {
		t.Error("expected circular dependency error")
	}
}

func TestDiscoverer_DetectCircularDependencies_SelfReference(t *testing.T) {
	d := NewDiscoverer("/tmp")
	d.modules["mod1"] = &Module{
		Name:     "mod1",
		Manifest: &Manifest{Depends: []string{"mod1"}},
	}

	err := d.DetectCircularDependencies()
	if err == nil {
		t.Error("expected circular dependency error for self-reference")
	}
}

func TestDiscoverer_Discover(t *testing.T) {
	// Create a temporary directory structure
	tmpDir, err := os.MkdirTemp("", "modules_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create a module directory
	modDir := filepath.Join(tmpDir, "testmod")
	if err := os.MkdirAll(modDir, 0755); err != nil {
		t.Fatalf("failed to create module dir: %v", err)
	}

	// Create manifest
	manifest := Manifest{
		Name:        "Test Module",
		Version:     "1.0.0",
		Description: "A test module",
		Author:      "Test Author",
		Depends:     []string{"base"},
	}
	manifestData, _ := json.Marshal(manifest)
	manifestPath := filepath.Join(modDir, "__manifest__.json")
	if err := os.WriteFile(manifestPath, manifestData, 0644); err != nil {
		t.Fatalf("failed to write manifest: %v", err)
	}

	// Discover modules
	d := NewDiscoverer(tmpDir)
	if err := d.Discover(); err != nil {
		t.Fatalf("discovery failed: %v", err)
	}

	// Check that module was discovered
	mod, err := d.GetModule("testmod")
	if err != nil {
		t.Fatalf("module not found: %v", err)
	}
	if mod.Manifest.Name != "Test Module" {
		t.Errorf("expected manifest name 'Test Module', got '%s'", mod.Manifest.Name)
	}
	if mod.Manifest.Version != "1.0.0" {
		t.Errorf("expected version '1.0.0', got '%s'", mod.Manifest.Version)
	}
	if mod.State != "uninstalled" {
		t.Errorf("expected state 'uninstalled', got '%s'", mod.State)
	}
}

func TestDiscoverer_Discover_InvalidManifest(t *testing.T) {
	// Create a temporary directory structure
	tmpDir, err := os.MkdirTemp("", "modules_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create a module directory with invalid manifest
	modDir := filepath.Join(tmpDir, "badmod")
	if err := os.MkdirAll(modDir, 0755); err != nil {
		t.Fatalf("failed to create module dir: %v", err)
	}

	// Write invalid JSON
	manifestPath := filepath.Join(modDir, "__manifest__.json")
	if err := os.WriteFile(manifestPath, []byte("not valid json"), 0644); err != nil {
		t.Fatalf("failed to write manifest: %v", err)
	}

	// Discover modules should fail
	d := NewDiscoverer(tmpDir)
	err = d.Discover()
	if err == nil {
		t.Error("expected error for invalid manifest")
	}
}

func TestDiscoverer_Discover_NoModules(t *testing.T) {
	// Create an empty temporary directory
	tmpDir, err := os.MkdirTemp("", "modules_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	d := NewDiscoverer(tmpDir)
	if err := d.Discover(); err != nil {
		t.Fatalf("discovery failed: %v", err)
	}

	modules := d.ListModules()
	if len(modules) != 0 {
		t.Errorf("expected 0 modules, got %d", len(modules))
	}
}

func TestManifest_Fields(t *testing.T) {
	m := Manifest{
		Name:        "Test",
		Version:     "1.0",
		Description: "Desc",
		Author:      "Author",
		Website:     "https://example.com",
		Depends:     []string{"base"},
		Data:        []string{"data.xml"},
		AutoInstall: true,
		Category:    "Sales",
		License:     "LGPL-3",
		Application: true,
	}

	if m.Name != "Test" {
		t.Errorf("expected Name 'Test', got '%s'", m.Name)
	}
	if !m.AutoInstall {
		t.Error("expected AutoInstall true")
	}
	if !m.Application {
		t.Error("expected Application true")
	}
	if len(m.Depends) != 1 || m.Depends[0] != "base" {
		t.Errorf("unexpected Depends: %v", m.Depends)
	}
}

func TestModule_Fields(t *testing.T) {
	m := Module{
		Name:  "test",
		Path:  "/path/to/test",
		State: "installed",
		Manifest: &Manifest{
			Name:    "Test Module",
			Version: "1.0.0",
		},
	}

	if m.Name != "test" {
		t.Errorf("expected Name 'test', got '%s'", m.Name)
	}
	if m.Path != "/path/to/test" {
		t.Errorf("expected Path '/path/to/test', got '%s'", m.Path)
	}
	if m.State != "installed" {
		t.Errorf("expected State 'installed', got '%s'", m.State)
	}
	if m.Manifest.Version != "1.0.0" {
		t.Errorf("expected Manifest.Version '1.0.0', got '%s'", m.Manifest.Version)
	}
}
