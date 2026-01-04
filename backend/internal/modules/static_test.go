package modules

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestNewStaticHandler(t *testing.T) {
	d := NewDiscoverer("/tmp")
	h := NewStaticHandler(d)
	if h == nil {
		t.Fatal("expected non-nil static handler")
	}
	if h.discoverer != d {
		t.Error("discoverer not set correctly")
	}
	if h.cacheAge != 24*time.Hour {
		t.Errorf("expected default cache age 24h, got %v", h.cacheAge)
	}
}

func TestStaticHandler_SetCacheAge(t *testing.T) {
	d := NewDiscoverer("/tmp")
	h := NewStaticHandler(d)

	h.SetCacheAge(1 * time.Hour)
	if h.cacheAge != 1*time.Hour {
		t.Errorf("expected cache age 1h, got %v", h.cacheAge)
	}
}

func TestStaticHandler_getContentType(t *testing.T) {
	d := NewDiscoverer("/tmp")
	h := NewStaticHandler(d)

	tests := []struct {
		file     string
		expected string
	}{
		{"styles.css", "text/css; charset=utf-8"},
		{"app.js", "application/javascript; charset=utf-8"},
		{"data.json", "application/json; charset=utf-8"},
		{"index.html", "text/html; charset=utf-8"},
		{"config.xml", "application/xml; charset=utf-8"},
		{"logo.svg", "image/svg+xml"},
		{"photo.png", "image/png"},
		{"image.jpg", "image/jpeg"},
		{"image.jpeg", "image/jpeg"},
		{"anim.gif", "image/gif"},
		{"favicon.ico", "image/x-icon"},
		{"font.woff", "font/woff"},
		{"font.woff2", "font/woff2"},
		{"font.ttf", "font/ttf"},
		{"font.eot", "application/vnd.ms-fontobject"},
		{"unknown.xyz", ""},
		{"noextension", ""},
	}

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			result := h.getContentType(tt.file)
			if result != tt.expected {
				t.Errorf("expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestStaticHandler_getContentType_CaseInsensitive(t *testing.T) {
	d := NewDiscoverer("/tmp")
	h := NewStaticHandler(d)

	// Test that extension matching is case insensitive
	tests := []struct {
		file     string
		expected string
	}{
		{"STYLES.CSS", "text/css; charset=utf-8"},
		{"App.JS", "application/javascript; charset=utf-8"},
		{"IMAGE.PNG", "image/png"},
	}

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			result := h.getContentType(tt.file)
			if result != tt.expected {
				t.Errorf("expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestStaticHandler_ListModuleAssets_ModuleNotFound(t *testing.T) {
	d := NewDiscoverer("/tmp")
	h := NewStaticHandler(d)

	_, err := h.ListModuleAssets("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent module")
	}
}

func TestStaticHandler_ListModuleAssets_NoStaticDir(t *testing.T) {
	// Create temp module without static directory
	tmpDir, err := os.MkdirTemp("", "static_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	d := NewDiscoverer(tmpDir)
	d.modules["testmod"] = &Module{
		Name: "testmod",
		Path: tmpDir,
	}
	h := NewStaticHandler(d)

	assets, err := h.ListModuleAssets("testmod")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(assets) != 0 {
		t.Errorf("expected 0 assets, got %d", len(assets))
	}
}

func TestStaticHandler_ListModuleAssets_WithAssets(t *testing.T) {
	// Create temp module with static directory
	tmpDir, err := os.MkdirTemp("", "static_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create static directory with files
	staticDir := filepath.Join(tmpDir, "static")
	cssDir := filepath.Join(staticDir, "css")
	if err := os.MkdirAll(cssDir, 0755); err != nil {
		t.Fatalf("failed to create static dir: %v", err)
	}

	// Create test files
	if err := os.WriteFile(filepath.Join(cssDir, "styles.css"), []byte("body {}"), 0644); err != nil {
		t.Fatalf("failed to create css file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "app.js"), []byte("// js"), 0644); err != nil {
		t.Fatalf("failed to create js file: %v", err)
	}

	d := NewDiscoverer(tmpDir)
	d.modules["testmod"] = &Module{
		Name: "testmod",
		Path: tmpDir,
	}
	h := NewStaticHandler(d)

	assets, err := h.ListModuleAssets("testmod")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(assets) != 2 {
		t.Errorf("expected 2 assets, got %d: %v", len(assets), assets)
	}
}

func TestStaticHandler_GetAllModuleAssets(t *testing.T) {
	// Create temp directories for modules
	tmpDir, err := os.MkdirTemp("", "static_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create mod1 with assets
	mod1Dir := filepath.Join(tmpDir, "mod1")
	mod1StaticDir := filepath.Join(mod1Dir, "static")
	if err := os.MkdirAll(mod1StaticDir, 0755); err != nil {
		t.Fatalf("failed to create mod1 static dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(mod1StaticDir, "style.css"), []byte(""), 0644); err != nil {
		t.Fatalf("failed to create css file: %v", err)
	}

	// Create mod2 without assets
	mod2Dir := filepath.Join(tmpDir, "mod2")
	if err := os.MkdirAll(mod2Dir, 0755); err != nil {
		t.Fatalf("failed to create mod2 dir: %v", err)
	}

	d := NewDiscoverer(tmpDir)
	d.modules["mod1"] = &Module{Name: "mod1", Path: mod1Dir}
	d.modules["mod2"] = &Module{Name: "mod2", Path: mod2Dir}

	h := NewStaticHandler(d)
	allAssets := h.GetAllModuleAssets()

	// mod1 should have assets
	if assets, ok := allAssets["mod1"]; !ok || len(assets) == 0 {
		t.Error("expected mod1 to have assets")
	}

	// mod2 should not be in the map (no assets)
	if _, ok := allAssets["mod2"]; ok {
		t.Error("mod2 should not have assets")
	}
}

func TestStaticHandler_GetAssetManifest(t *testing.T) {
	// Create temp directories for modules
	tmpDir, err := os.MkdirTemp("", "static_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create module with css and js
	modDir := filepath.Join(tmpDir, "testmod")
	staticDir := filepath.Join(modDir, "static")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		t.Fatalf("failed to create static dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "app.css"), []byte(""), 0644); err != nil {
		t.Fatalf("failed to create css file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "app.js"), []byte(""), 0644); err != nil {
		t.Fatalf("failed to create js file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "data.json"), []byte("{}"), 0644); err != nil {
		t.Fatalf("failed to create json file: %v", err)
	}

	d := NewDiscoverer(tmpDir)
	d.modules["testmod"] = &Module{Name: "testmod", Path: modDir}

	h := NewStaticHandler(d)
	manifest := h.GetAssetManifest()

	if m, ok := manifest["testmod"]; !ok {
		t.Fatal("expected testmod in manifest")
	} else {
		if len(m.CSS) != 1 {
			t.Errorf("expected 1 CSS file, got %d", len(m.CSS))
		}
		if len(m.JS) != 1 {
			t.Errorf("expected 1 JS file, got %d", len(m.JS))
		}
		// JSON should not be included
	}
}

func TestStaticHandler_ServeStatic_ModuleNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	d := NewDiscoverer("/tmp")
	h := NewStaticHandler(d)

	router.GET("/static/:module/*filepath", h.ServeStatic())

	req := httptest.NewRequest("GET", "/static/nonexistent/file.css", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestStaticHandler_ServeStatic_DirectoryTraversal(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tmpDir, err := os.MkdirTemp("", "static_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	d := NewDiscoverer(tmpDir)
	d.modules["testmod"] = &Module{Name: "testmod", Path: tmpDir}
	h := NewStaticHandler(d)

	router := gin.New()
	router.GET("/static/:module/*filepath", h.ServeStatic())

	// Attempt directory traversal
	req := httptest.NewRequest("GET", "/static/testmod/../../../etc/passwd", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for directory traversal, got %d", w.Code)
	}
}

func TestStaticHandler_ServeStatic_FileNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tmpDir, err := os.MkdirTemp("", "static_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create static directory but no file
	staticDir := filepath.Join(tmpDir, "static")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		t.Fatalf("failed to create static dir: %v", err)
	}

	d := NewDiscoverer(tmpDir)
	d.modules["testmod"] = &Module{Name: "testmod", Path: tmpDir}
	h := NewStaticHandler(d)

	router := gin.New()
	router.GET("/static/:module/*filepath", h.ServeStatic())

	req := httptest.NewRequest("GET", "/static/testmod/nonexistent.css", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for missing file, got %d", w.Code)
	}
}

func TestStaticHandler_ServeStatic_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tmpDir, err := os.MkdirTemp("", "static_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create static directory with file
	staticDir := filepath.Join(tmpDir, "static")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		t.Fatalf("failed to create static dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "style.css"), []byte("body{}"), 0644); err != nil {
		t.Fatalf("failed to create css file: %v", err)
	}

	d := NewDiscoverer(tmpDir)
	d.modules["testmod"] = &Module{Name: "testmod", Path: tmpDir}
	h := NewStaticHandler(d)

	router := gin.New()
	router.GET("/static/:module/*filepath", h.ServeStatic())

	req := httptest.NewRequest("GET", "/static/testmod/style.css", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	contentType := w.Header().Get("Content-Type")
	if contentType != "text/css; charset=utf-8" {
		t.Errorf("expected Content-Type 'text/css; charset=utf-8', got '%s'", contentType)
	}
}

func TestStaticHandler_ServeStatic_Directory(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tmpDir, err := os.MkdirTemp("", "static_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create static directory with subdirectory
	staticDir := filepath.Join(tmpDir, "static", "css")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		t.Fatalf("failed to create static dir: %v", err)
	}

	d := NewDiscoverer(tmpDir)
	d.modules["testmod"] = &Module{Name: "testmod", Path: tmpDir}
	h := NewStaticHandler(d)

	router := gin.New()
	router.GET("/static/:module/*filepath", h.ServeStatic())

	// Try to access directory (should return 404)
	req := httptest.NewRequest("GET", "/static/testmod/css", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for directory access, got %d", w.Code)
	}
}

func TestAssetManifest_Fields(t *testing.T) {
	m := AssetManifest{
		CSS: []string{"/static/mod/style.css"},
		JS:  []string{"/static/mod/app.js"},
	}

	if len(m.CSS) != 1 || m.CSS[0] != "/static/mod/style.css" {
		t.Errorf("unexpected CSS: %v", m.CSS)
	}
	if len(m.JS) != 1 || m.JS[0] != "/static/mod/app.js" {
		t.Errorf("unexpected JS: %v", m.JS)
	}
}
