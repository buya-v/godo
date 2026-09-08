package rest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"
)

// writeModuleManifest creates a synthetic module directory under root with a
// minimal __manifest__.json. Using synthetic modules keeps this test isolated:
// it exercises the REST lifecycle API without registering the real base/crm/
// product Go models (which would change the shared test registry and disturb
// unrelated model tests).
func writeModuleManifest(t *testing.T, root, name, version string, depends []string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	manifest := map[string]interface{}{
		"name":        name,
		"version":     version,
		"description": name + " synthetic module for lifecycle API tests",
		"depends":     depends,
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest %s: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "__manifest__.json"), data, 0o644); err != nil {
		t.Fatalf("write manifest %s: %v", name, err)
	}
}

// moduleLifecycleRouter builds a test router with the module management REST
// routes wired to a discoverer/installer backed by the given module directory.
func moduleLifecycleRouter(t *testing.T, moduleDir string) (*Router, *modules.Installer) {
	t.Helper()
	router, pool := setupTestRouter(t)
	reg := registry.GetRegistry()

	discoverer := modules.NewDiscoverer(moduleDir)
	if err := discoverer.Discover(); err != nil {
		t.Fatalf("discover modules: %v", err)
	}
	loader := modules.NewLoader(discoverer, reg, pool)
	installer := modules.NewInstaller(discoverer, loader, pool, reg)

	mr := NewModuleRouter(discoverer, installer, pool, nil)
	mr.SetupModuleRoutes(router.engine.Group("/api/v1"))

	return router, installer
}

// doModuleRequest issues a request against the module routes with an optional
// bearer token (the test middleware maps token "1" to the superuser and any
// other numeric token to a regular user).
func doModuleRequest(t *testing.T, router *Router, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)
	return w
}

// TestModuleLifecycleAPI verifies that modules can be installed, listed, and
// uninstalled through the supported REST lifecycle APIs (POST /modules/:name/
// install, GET /modules, GET /modules/:name/status, POST /modules/:name/
// uninstall) with the expected authorization boundaries and dependency
// resolution. It uses synthetic modules so it needs no external Odoo instance.
func TestModuleLifecycleAPI(t *testing.T) {
	ctx := context.Background()

	root := t.TempDir()
	writeModuleManifest(t, root, "base", "1.0.0", nil)
	writeModuleManifest(t, root, "crm", "1.0.0", []string{"base"})
	writeModuleManifest(t, root, "product", "1.0.0", []string{"base"})

	router, installer := moduleLifecycleRouter(t, root)

	// Best-effort cleanup from any previous run, in reverse dependency order.
	for _, name := range []string{"crm", "product", "base"} {
		_ = installer.Uninstall(ctx, name)
	}

	// Unauthenticated access must be rejected.
	if w := doModuleRequest(t, router, http.MethodGet, "/api/v1/modules", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated list = %d, want %d: %s", w.Code, http.StatusUnauthorized, w.Body.String())
	}

	// A non-superuser cannot install modules.
	if w := doModuleRequest(t, router, http.MethodPost, "/api/v1/modules/crm/install", "2"); w.Code != http.StatusForbidden {
		t.Fatalf("non-superuser install = %d, want %d: %s", w.Code, http.StatusForbidden, w.Body.String())
	}

	// Installing crm must resolve and install its base dependency.
	if w := doModuleRequest(t, router, http.MethodPost, "/api/v1/modules/crm/install", "1"); w.Code != http.StatusOK {
		t.Fatalf("install crm = %d: %s", w.Code, w.Body.String())
	}

	// Both base (dependency) and crm are now installed.
	for _, name := range []string{"base", "crm"} {
		w := doModuleRequest(t, router, http.MethodGet, "/api/v1/modules/"+name+"/status", "1")
		if w.Code != http.StatusOK {
			t.Fatalf("%s status = %d: %s", name, w.Code, w.Body.String())
		}
		var statusResp struct {
			Installed bool   `json:"installed"`
			State     string `json:"state"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &statusResp); err != nil {
			t.Fatalf("decode %s status: %v", name, err)
		}
		if !statusResp.Installed || statusResp.State != string(modules.StateInstalled) {
			t.Fatalf("%s status = %+v, want installed/installed", name, statusResp)
		}
	}

	// Re-install must be idempotent.
	if w := doModuleRequest(t, router, http.MethodPost, "/api/v1/modules/crm/install", "1"); w.Code != http.StatusOK {
		t.Fatalf("re-install crm = %d: %s", w.Code, w.Body.String())
	}

	// Install a second business module that shares the base dependency.
	if w := doModuleRequest(t, router, http.MethodPost, "/api/v1/modules/product/install", "1"); w.Code != http.StatusOK {
		t.Fatalf("install product = %d: %s", w.Code, w.Body.String())
	}

	// List reports the installed modules.
	w := doModuleRequest(t, router, http.MethodGet, "/api/v1/modules", "1")
	if w.Code != http.StatusOK {
		t.Fatalf("list modules = %d: %s", w.Code, w.Body.String())
	}
	var listResp struct {
		Modules []ModuleInfo `json:"modules"`
		Count   int          `json:"count"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	installed := make(map[string]bool)
	for _, mod := range listResp.Modules {
		installed[mod.Name] = mod.Installed
	}
	for _, name := range []string{"base", "crm", "product"} {
		if !installed[name] {
			t.Fatalf("module %s not reported installed in list (installed map: %v)", name, installed)
		}
	}

	// The base module is protected from uninstall through the API.
	if w := doModuleRequest(t, router, http.MethodPost, "/api/v1/modules/base/uninstall", "1"); w.Code != http.StatusForbidden {
		t.Fatalf("uninstall base = %d, want %d: %s", w.Code, http.StatusForbidden, w.Body.String())
	}

	// Business modules uninstall in reverse dependency order through the API.
	for _, name := range []string{"crm", "product"} {
		if w := doModuleRequest(t, router, http.MethodPost, "/api/v1/modules/"+name+"/uninstall", "1"); w.Code != http.StatusOK {
			t.Fatalf("uninstall %s = %d: %s", name, w.Code, w.Body.String())
		}
	}

	// The REST API intentionally forbids uninstalling base; clean it up through
	// the internal installer so the shared test database is left tidy.
	if err := installer.Uninstall(ctx, "base"); err != nil {
		t.Fatalf("cleanup uninstall base: %v", err)
	}
}
