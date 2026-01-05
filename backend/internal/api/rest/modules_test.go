package rest

import (
	"testing"
)

func TestModuleInfo_Structure(t *testing.T) {
	info := ModuleInfo{
		Name:         "crm",
		Version:      "1.0.0",
		Description:  "Customer Relationship Management",
		Author:       "GODO",
		Website:      "https://godo.io",
		Category:     "Sales",
		License:      "MIT",
		Application:  true,
		AutoInstall:  false,
		Depends:      []string{"base", "contacts"},
		State:        "installed",
		Installed:    true,
		CanUninstall: true,
		Dependents:   []string{},
	}

	if info.Name != "crm" {
		t.Errorf("Expected name 'crm', got %s", info.Name)
	}
	if info.Version != "1.0.0" {
		t.Errorf("Expected version '1.0.0', got %s", info.Version)
	}
	if !info.Application {
		t.Error("Expected application to be true")
	}
	if len(info.Depends) != 2 {
		t.Errorf("Expected 2 dependencies, got %d", len(info.Depends))
	}
	if !info.Installed {
		t.Error("Expected installed to be true")
	}
	if !info.CanUninstall {
		t.Error("Expected canUninstall to be true")
	}
}

func TestModuleInfo_WithDependents(t *testing.T) {
	info := ModuleInfo{
		Name:         "base",
		State:        "installed",
		Installed:    true,
		CanUninstall: false,
		Dependents:   []string{"crm", "sales", "contacts"},
	}

	if info.CanUninstall {
		t.Error("Expected canUninstall to be false for module with dependents")
	}
	if len(info.Dependents) != 3 {
		t.Errorf("Expected 3 dependents, got %d", len(info.Dependents))
	}
}

func TestModuleInfo_Uninstalled(t *testing.T) {
	info := ModuleInfo{
		Name:         "crm",
		State:        "uninstalled",
		Installed:    false,
		CanUninstall: false,
	}

	if info.Installed {
		t.Error("Expected installed to be false")
	}
	if info.CanUninstall {
		t.Error("Expected canUninstall to be false for uninstalled module")
	}
}

func TestNewModuleRouter(t *testing.T) {
	// Test that NewModuleRouter creates a valid router with nil dependencies
	// This tests the constructor without requiring actual dependencies
	router := NewModuleRouter(nil, nil, nil, nil)
	if router == nil {
		t.Error("Expected non-nil router")
	}
}
