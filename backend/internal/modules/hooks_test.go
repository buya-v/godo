package modules

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestNewHookManager(t *testing.T) {
	hm := NewHookManager()
	if hm == nil {
		t.Fatal("expected non-nil hook manager")
	}
}

func TestRegisterPostInstallHook(t *testing.T) {
	// Clear any existing hooks first
	delete(postInstallHooks, "test_module")

	called := false
	RegisterPostInstallHook("test_module", func(ctx context.Context) error {
		called = true
		return nil
	})

	hook := getPostInstallHook("test_module")
	if hook == nil {
		t.Fatal("expected hook to be registered")
	}

	// Call the hook
	err := hook(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Error("hook was not called")
	}

	// Cleanup
	delete(postInstallHooks, "test_module")
}

func TestRegisterPreUninstallHook(t *testing.T) {
	// Clear any existing hooks first
	delete(preUninstallHooks, "test_module")

	called := false
	RegisterPreUninstallHook("test_module", func(ctx context.Context) error {
		called = true
		return nil
	})

	hook := getPreUninstallHook("test_module")
	if hook == nil {
		t.Fatal("expected hook to be registered")
	}

	err := hook(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Error("hook was not called")
	}

	// Cleanup
	delete(preUninstallHooks, "test_module")
}

func TestRegisterPreUpgradeHook(t *testing.T) {
	// Clear any existing hooks first
	delete(preUpgradeHooks, "test_module")

	var receivedVersion string
	RegisterPreUpgradeHook("test_module", func(ctx context.Context, fromVersion string) error {
		receivedVersion = fromVersion
		return nil
	})

	hook := getPreUpgradeHook("test_module")
	if hook == nil {
		t.Fatal("expected hook to be registered")
	}

	err := hook(context.Background(), "1.0.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receivedVersion != "1.0.0" {
		t.Errorf("expected version '1.0.0', got '%s'", receivedVersion)
	}

	// Cleanup
	delete(preUpgradeHooks, "test_module")
}

func TestRegisterPostUpgradeHook(t *testing.T) {
	// Clear any existing hooks first
	delete(postUpgradeHooks, "test_module")

	var receivedVersion string
	RegisterPostUpgradeHook("test_module", func(ctx context.Context, fromVersion string) error {
		receivedVersion = fromVersion
		return nil
	})

	hook := getPostUpgradeHook("test_module")
	if hook == nil {
		t.Fatal("expected hook to be registered")
	}

	err := hook(context.Background(), "2.0.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receivedVersion != "2.0.0" {
		t.Errorf("expected version '2.0.0', got '%s'", receivedVersion)
	}

	// Cleanup
	delete(postUpgradeHooks, "test_module")
}

func TestGetHook_NotRegistered(t *testing.T) {
	hook := getPostInstallHook("nonexistent_module")
	if hook != nil {
		t.Error("expected nil for unregistered hook")
	}
}

func TestHookManager_RunPostInstall_NoHook(t *testing.T) {
	hm := NewHookManager()

	// Create temp directory without post_install.go
	tmpDir, err := os.MkdirTemp("", "hook_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	module := &Module{
		Name: "test_no_hook",
		Path: tmpDir,
	}

	// Should succeed with no hook
	err = hm.RunPostInstall(context.Background(), module)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestHookManager_RunPostInstall_WithRegisteredHook(t *testing.T) {
	// Clear any existing hooks
	delete(postInstallHooks, "test_with_hook")

	called := false
	RegisterPostInstallHook("test_with_hook", func(ctx context.Context) error {
		called = true
		return nil
	})

	hm := NewHookManager()

	// Create temp directory with post_install.go
	tmpDir, err := os.MkdirTemp("", "hook_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create post_install.go file
	postInstallPath := filepath.Join(tmpDir, "post_install.go")
	if err := os.WriteFile(postInstallPath, []byte("package test"), 0644); err != nil {
		t.Fatalf("failed to create post_install.go: %v", err)
	}

	module := &Module{
		Name: "test_with_hook",
		Path: tmpDir,
	}

	err = hm.RunPostInstall(context.Background(), module)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Error("post-install hook was not called")
	}

	// Cleanup
	delete(postInstallHooks, "test_with_hook")
}

func TestHookManager_RunPostInstall_HookReturnsError(t *testing.T) {
	// Clear any existing hooks
	delete(postInstallHooks, "test_error_hook")

	expectedErr := errors.New("hook failed")
	RegisterPostInstallHook("test_error_hook", func(ctx context.Context) error {
		return expectedErr
	})

	hm := NewHookManager()

	// Create temp directory with post_install.go
	tmpDir, err := os.MkdirTemp("", "hook_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	postInstallPath := filepath.Join(tmpDir, "post_install.go")
	if err := os.WriteFile(postInstallPath, []byte("package test"), 0644); err != nil {
		t.Fatalf("failed to create post_install.go: %v", err)
	}

	module := &Module{
		Name: "test_error_hook",
		Path: tmpDir,
	}

	err = hm.RunPostInstall(context.Background(), module)
	if err != expectedErr {
		t.Errorf("expected error '%v', got '%v'", expectedErr, err)
	}

	// Cleanup
	delete(postInstallHooks, "test_error_hook")
}

func TestHookManager_RunPreUninstall(t *testing.T) {
	// Clear any existing hooks
	delete(preUninstallHooks, "test_preuninstall")

	called := false
	RegisterPreUninstallHook("test_preuninstall", func(ctx context.Context) error {
		called = true
		return nil
	})

	hm := NewHookManager()
	module := &Module{
		Name: "test_preuninstall",
		Path: "/tmp/test",
	}

	err := hm.RunPreUninstall(context.Background(), module)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Error("pre-uninstall hook was not called")
	}

	// Cleanup
	delete(preUninstallHooks, "test_preuninstall")
}

func TestHookManager_RunPreUninstall_NoHook(t *testing.T) {
	hm := NewHookManager()
	module := &Module{
		Name: "nonexistent_module",
		Path: "/tmp/test",
	}

	err := hm.RunPreUninstall(context.Background(), module)
	if err != nil {
		t.Fatalf("unexpected error for missing hook: %v", err)
	}
}

func TestHookManager_RunPreUpgrade(t *testing.T) {
	// Clear any existing hooks
	delete(preUpgradeHooks, "test_preupgrade")

	var receivedVersion string
	RegisterPreUpgradeHook("test_preupgrade", func(ctx context.Context, fromVersion string) error {
		receivedVersion = fromVersion
		return nil
	})

	hm := NewHookManager()
	module := &Module{
		Name: "test_preupgrade",
		Path: "/tmp/test",
	}

	err := hm.RunPreUpgrade(context.Background(), module, "1.0.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receivedVersion != "1.0.0" {
		t.Errorf("expected version '1.0.0', got '%s'", receivedVersion)
	}

	// Cleanup
	delete(preUpgradeHooks, "test_preupgrade")
}

func TestHookManager_RunPreUpgrade_NoHook(t *testing.T) {
	hm := NewHookManager()
	module := &Module{
		Name: "nonexistent_module",
		Path: "/tmp/test",
	}

	err := hm.RunPreUpgrade(context.Background(), module, "1.0.0")
	if err != nil {
		t.Fatalf("unexpected error for missing hook: %v", err)
	}
}

func TestHookManager_RunPostUpgrade(t *testing.T) {
	// Clear any existing hooks
	delete(postUpgradeHooks, "test_postupgrade")

	var receivedVersion string
	RegisterPostUpgradeHook("test_postupgrade", func(ctx context.Context, fromVersion string) error {
		receivedVersion = fromVersion
		return nil
	})

	hm := NewHookManager()
	module := &Module{
		Name: "test_postupgrade",
		Path: "/tmp/test",
	}

	err := hm.RunPostUpgrade(context.Background(), module, "2.0.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receivedVersion != "2.0.0" {
		t.Errorf("expected version '2.0.0', got '%s'", receivedVersion)
	}

	// Cleanup
	delete(postUpgradeHooks, "test_postupgrade")
}

func TestHookManager_RunPostUpgrade_NoHook(t *testing.T) {
	hm := NewHookManager()
	module := &Module{
		Name: "nonexistent_module",
		Path: "/tmp/test",
	}

	err := hm.RunPostUpgrade(context.Background(), module, "2.0.0")
	if err != nil {
		t.Fatalf("unexpected error for missing hook: %v", err)
	}
}

func TestCallHook_ValidFunc(t *testing.T) {
	called := false
	hook := func(ctx context.Context) error {
		called = true
		return nil
	}

	err := CallHook(hook, context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Error("hook was not called")
	}
}

func TestCallHook_ReturnsError(t *testing.T) {
	expectedErr := errors.New("hook error")
	hook := func(ctx context.Context) error {
		return expectedErr
	}

	err := CallHook(hook, context.Background())
	if err != expectedErr {
		t.Errorf("expected error '%v', got '%v'", expectedErr, err)
	}
}

func TestCallHook_NotAFunction(t *testing.T) {
	err := CallHook("not a function", context.Background())
	if err == nil {
		t.Error("expected error for non-function")
	}
}

func TestCallHook_WrongSignature(t *testing.T) {
	// Function with wrong number of inputs
	wrongInputs := func() error {
		return nil
	}
	err := CallHook(wrongInputs, context.Background())
	if err == nil {
		t.Error("expected error for wrong function signature")
	}

	// Function with wrong number of outputs
	wrongOutputs := func(ctx context.Context) (string, error) {
		return "", nil
	}
	err = CallHook(wrongOutputs, context.Background())
	if err == nil {
		t.Error("expected error for wrong function signature")
	}
}

func TestLoadPluginHook_NotFound(t *testing.T) {
	_, err := LoadPluginHook("/nonexistent/path", "test_hook")
	if err == nil {
		t.Error("expected error for missing plugin")
	}
}

func TestModuleState_Constants(t *testing.T) {
	// Verify module state constants are defined correctly
	if StateUninstalled != "uninstalled" {
		t.Errorf("expected StateUninstalled 'uninstalled', got '%s'", StateUninstalled)
	}
	if StateInstalled != "installed" {
		t.Errorf("expected StateInstalled 'installed', got '%s'", StateInstalled)
	}
	if StateToUpgrade != "to_upgrade" {
		t.Errorf("expected StateToUpgrade 'to_upgrade', got '%s'", StateToUpgrade)
	}
	if StateToRemove != "to_remove" {
		t.Errorf("expected StateToRemove 'to_remove', got '%s'", StateToRemove)
	}
}
