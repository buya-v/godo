package modules

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		input    int64
		expected string
	}{
		{0, "0 B"},
		{500, "500 B"},
		{1023, "1023 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{1048576, "1.0 MB"},
		{1073741824, "1.0 GB"},
		{1099511627776, "1.0 TB"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			result := formatBytes(tt.input)
			if result != tt.expected {
				t.Errorf("formatBytes(%d) = %s, want %s", tt.input, result, tt.expected)
			}
		})
	}
}

func TestStaticHandler_ClearCache(t *testing.T) {
	discoverer := NewDiscoverer("./test_modules")
	handler := NewStaticHandler(discoverer)

	// Add something to both caches
	handler.etagMu.Lock()
	handler.etagCache["test"] = "test-etag"
	handler.etagMu.Unlock()

	handler.contentMu.Lock()
	handler.contentCache["test"] = []byte("test-content")
	handler.contentMu.Unlock()

	// Clear cache
	handler.ClearCache()

	// Check caches are empty
	handler.etagMu.RLock()
	if len(handler.etagCache) != 0 {
		t.Errorf("expected empty etag cache, got %d entries", len(handler.etagCache))
	}
	handler.etagMu.RUnlock()

	handler.contentMu.RLock()
	if len(handler.contentCache) != 0 {
		t.Errorf("expected empty content cache, got %d entries", len(handler.contentCache))
	}
	handler.contentMu.RUnlock()
}

func TestStaticHandler_GetAssetStats(t *testing.T) {
	discoverer := NewDiscoverer("../../modules")
	handler := NewStaticHandler(discoverer)

	// Discover modules first
	discoverer.Discover()

	stats := handler.GetAssetStats()

	// Check that stats has expected keys
	if _, ok := stats["total_files"]; !ok {
		t.Error("expected 'total_files' in stats")
	}
	if _, ok := stats["total_size"]; !ok {
		t.Error("expected 'total_size' in stats")
	}
	if _, ok := stats["total_size_mb"]; !ok {
		t.Error("expected 'total_size_mb' in stats")
	}
	if _, ok := stats["by_type"]; !ok {
		t.Error("expected 'by_type' in stats")
	}
	if _, ok := stats["modules"]; !ok {
		t.Error("expected 'modules' in stats")
	}
}

func TestStaticHandler_GetVersionedAssetURL_ModuleNotFound(t *testing.T) {
	discoverer := NewDiscoverer("./nonexistent_modules")
	handler := NewStaticHandler(discoverer)

	// Get versioned URL for non-existent module
	url := handler.GetVersionedAssetURL("nonexistent", "test.js")

	// Should return plain URL without hash
	expected := "/static/nonexistent/test.js"
	if url != expected {
		t.Errorf("expected %s, got %s", expected, url)
	}
}

func TestStaticHandler_GetAssetInfo_ModuleNotFound(t *testing.T) {
	discoverer := NewDiscoverer("./nonexistent_modules")
	handler := NewStaticHandler(discoverer)

	// Get asset info for non-existent module
	info := handler.GetAssetInfo("nonexistent", "test.js")

	// Should return plain URL
	expected := "/static/nonexistent/test.js"
	if info.URL != expected {
		t.Errorf("expected URL %s, got %s", expected, info.URL)
	}
}

func TestStaticHandler_SetCacheAgeVariants(t *testing.T) {
	discoverer := NewDiscoverer("./test_modules")
	handler := NewStaticHandler(discoverer)

	// Test setting different cache ages
	handler.SetCacheAge(3600 * time.Second)
	if handler.GetCacheAge() != 3600*time.Second {
		t.Errorf("expected cache age 3600s, got %v", handler.GetCacheAge())
	}

	handler.SetCacheAge(0)
	if handler.GetCacheAge() != 0 {
		t.Errorf("expected cache age 0, got %v", handler.GetCacheAge())
	}
}

func TestStaticHandler_GetContentType(t *testing.T) {
	discoverer := NewDiscoverer("./test_modules")
	handler := NewStaticHandler(discoverer)

	tests := []struct {
		filename string
		expected string
	}{
		{"test.css", "text/css; charset=utf-8"},
		{"test.js", "application/javascript; charset=utf-8"},
		{"test.mjs", "application/javascript; charset=utf-8"},
		{"test.json", "application/json; charset=utf-8"},
		{"test.map", "application/json; charset=utf-8"},
		{"test.html", "text/html; charset=utf-8"},
		{"test.xml", "application/xml; charset=utf-8"},
		{"test.png", "image/png"},
		{"test.jpg", "image/jpeg"},
		{"test.svg", "image/svg+xml"},
		{"test.woff", "font/woff"},
		{"test.woff2", "font/woff2"},
		{"test.ttf", "font/ttf"},
		{"test.otf", "font/otf"},
		{"test.pdf", "application/pdf"},
		{"test.wasm", "application/wasm"},
		{"test.txt", "text/plain; charset=utf-8"},
		{"test.unknown", ""},
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			result := handler.getContentType(tt.filename)
			if result != tt.expected {
				t.Errorf("getContentType(%s) = %s, want %s", tt.filename, result, tt.expected)
			}
		})
	}
}

func TestStaticHandler_LoadStaticAsset(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "static_cov_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create test_module/static/test.css
	staticDir := filepath.Join(tmpDir, "test_module", "static")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		t.Fatalf("failed to create static dir: %v", err)
	}
	cssContent := []byte("body { background: #fff; }")
	if err := os.WriteFile(filepath.Join(staticDir, "test.css"), cssContent, 0644); err != nil {
		t.Fatalf("failed to write test.css: %v", err)
	}

	discoverer := NewDiscoverer(tmpDir)
	discoverer.modules["test_module"] = &Module{
		Name: "test_module",
		Path: filepath.Join(tmpDir, "test_module"),
	}

	handler := NewStaticHandler(discoverer)
	handler.SetDev(false)
	handler.SetCacheAge(3600 * time.Second)

	// Test direct asset loading and caching
	content, contentType, err := handler.LoadStaticAsset("test_module", "test.css")
	if err != nil {
		t.Fatalf("LoadStaticAsset failed: %v", err)
	}
	if string(content) != string(cssContent) {
		t.Errorf("expected content %q, got %q", string(cssContent), string(content))
	}
	if contentType != "text/css; charset=utf-8" {
		t.Errorf("expected Content-Type text/css; charset=utf-8, got %q", contentType)
	}

	// Create a test HTTP request
	req, err := http.NewRequest("GET", "/static/test_module/test.css", nil)
	if err != nil {
		t.Fatal(err)
	}

	// Create a response recorder
	rr := httptest.NewRecorder()

	// Serve the request via ServeHTTP
	handler.ServeHTTP(rr, req)

	// Check the response status code
	if status := rr.Code; status != http.StatusOK {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}

	// Check the content type header
	expectedContentType := "text/css; charset=utf-8"
	if contentType := rr.Header().Get("Content-Type"); contentType != expectedContentType {
		t.Errorf("handler returned wrong content type: got %v want %v", contentType, expectedContentType)
	}

	// Check the cache control header
	expectedCacheControl := "public, max-age=3600"
	if cacheControl := rr.Header().Get("Cache-Control"); cacheControl != expectedCacheControl {
		t.Errorf("handler returned wrong cache control: got %v want %v", cacheControl, expectedCacheControl)
	}

	// Check the ETag header
	etag := rr.Header().Get("ETag")
	if etag == "" {
		t.Errorf("expected non-empty ETag header")
	}

	// Test conditional request with If-None-Match
	reqCond, _ := http.NewRequest("GET", "/static/test_module/test.css", nil)
	reqCond.Header.Set("If-None-Match", etag)
	rrCond := httptest.NewRecorder()
	handler.ServeHTTP(rrCond, reqCond)
	if rrCond.Code != http.StatusNotModified {
		t.Errorf("expected 304 Not Modified, got %d", rrCond.Code)
	}

	// Test conditional request with If-Modified-Since
	reqMod, _ := http.NewRequest("GET", "/static/test_module/test.css", nil)
	reqMod.Header.Set("If-Modified-Since", time.Now().Add(1*time.Hour).UTC().Format(http.TimeFormat))
	rrMod := httptest.NewRecorder()
	handler.ServeHTTP(rrMod, reqMod)
	if rrMod.Code != http.StatusNotModified {
		t.Errorf("expected 304 Not Modified for future If-Modified-Since, got %d", rrMod.Code)
	}
}

func TestStaticHandler_LoadNonExistentStaticAsset(t *testing.T) {
	discoverer := NewDiscoverer("./test_modules")
	handler := NewStaticHandler(discoverer)

	// Direct load should return error
	_, _, err := handler.LoadStaticAsset("test_module", "nonexistent.js")
	if err == nil {
		t.Error("expected error for nonexistent asset")
	}

	// Create a test HTTP request
	req, err := http.NewRequest("GET", "/static/test_module/nonexistent.js", nil)
	if err != nil {
		t.Fatal(err)
	}

	// Create a response recorder
	rr := httptest.NewRecorder()

	// Serve the request
	handler.ServeHTTP(rr, req)

	// Check the response status code
	if status := rr.Code; status != http.StatusNotFound {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusNotFound)
	}
}

func TestStaticHandler_PreloadAndModuleAssets(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "static_preload_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	modDir := filepath.Join(tmpDir, "mod_a")
	staticDir := filepath.Join(modDir, "static")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		t.Fatalf("failed to create dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "app.js"), []byte("console.log('hi');"), 0644); err != nil {
		t.Fatalf("failed to write app.js: %v", err)
	}

	discoverer := NewDiscoverer(tmpDir)
	discoverer.modules["mod_a"] = &Module{
		Name: "mod_a",
		Path: modDir,
	}

	handler := NewStaticHandler(discoverer)

	// Preload all assets
	if err := handler.PreloadAssets(); err != nil {
		t.Fatalf("PreloadAssets failed: %v", err)
	}

	// Check loaded module assets
	assets, err := handler.LoadModuleAssets("mod_a")
	if err != nil {
		t.Fatalf("LoadModuleAssets failed: %v", err)
	}
	if len(assets) != 1 {
		t.Errorf("expected 1 asset, got %d", len(assets))
	}
	if _, ok := assets["app.js"]; !ok {
		t.Error("expected app.js in loaded assets")
	}
}

func TestStaticHandler_ServeHTTP_EdgeCases(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "static_edge_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	modDir := filepath.Join(tmpDir, "mod_b")
	staticDir := filepath.Join(modDir, "static")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		t.Fatalf("failed to create dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "edge.txt"), []byte("edge test"), 0644); err != nil {
		t.Fatalf("failed to write edge.txt: %v", err)
	}

	discoverer := NewDiscoverer(tmpDir)
	discoverer.modules["mod_b"] = &Module{Name: "mod_b", Path: modDir}
	handler := NewStaticHandler(discoverer)

	// 1. Invalid method (POST)
	reqPost, _ := http.NewRequest("POST", "/static/mod_b/edge.txt", nil)
	rrPost := httptest.NewRecorder()
	handler.ServeHTTP(rrPost, reqPost)
	if rrPost.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405 for POST, got %d", rrPost.Code)
	}

	// 2. Directory traversal
	reqTrav, _ := http.NewRequest("GET", "/static/mod_b/../secret.txt", nil)
	rrTrav := httptest.NewRecorder()
	handler.ServeHTTP(rrTrav, reqTrav)
	if rrTrav.Code != http.StatusForbidden && rrTrav.Code != http.StatusNotFound {
		t.Errorf("expected 403 or 404 for directory traversal, got %d", rrTrav.Code)
	}

	// 3. HEAD request
	reqHead, _ := http.NewRequest("HEAD", "/static/mod_b/edge.txt", nil)
	rrHead := httptest.NewRecorder()
	handler.ServeHTTP(rrHead, reqHead)
	if rrHead.Code != http.StatusOK {
		t.Errorf("expected 200 for HEAD, got %d", rrHead.Code)
	}
	if rrHead.Body.Len() != 0 {
		t.Errorf("expected empty body for HEAD, got %d bytes", rrHead.Body.Len())
	}

	// 4. Dev mode cache control
	handler.SetDev(true)
	if !handler.IsDev() {
		t.Error("expected IsDev() to be true")
	}
	reqDev, _ := http.NewRequest("GET", "/static/mod_b/edge.txt", nil)
	rrDev := httptest.NewRecorder()
	handler.ServeHTTP(rrDev, reqDev)
	if cc := rrDev.Header().Get("Cache-Control"); cc != "no-cache, must-revalidate" {
		t.Errorf("expected dev Cache-Control 'no-cache, must-revalidate', got %q", cc)
	}

	// 5. Zero cache age in prod
	handler.SetDev(false)
	handler.SetCacheAge(0)
	reqZero, _ := http.NewRequest("GET", "/static/mod_b/edge.txt", nil)
	rrZero := httptest.NewRecorder()
	handler.ServeHTTP(rrZero, reqZero)
	if cc := rrZero.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("expected prod zero cache Cache-Control 'no-cache', got %q", cc)
	}
}
