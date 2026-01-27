package modules

import (
	"testing"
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

	// Add something to the cache first
	handler.etagMu.Lock()
	handler.etagCache["test"] = "test-etag"
	handler.etagMu.Unlock()

	// Clear cache
	handler.ClearCache()

	// Check cache is empty
	handler.etagMu.RLock()
	defer handler.etagMu.RUnlock()
	if len(handler.etagCache) != 0 {
		t.Errorf("expected empty cache, got %d entries", len(handler.etagCache))
	}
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
	info := handler.getAssetInfo("nonexistent", "test.js")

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
	handler.SetCacheAge(3600)
	if handler.cacheAge != 3600 {
		t.Errorf("expected cache age 3600, got %d", handler.cacheAge)
	}

	handler.SetCacheAge(0)
	if handler.cacheAge != 0 {
		t.Errorf("expected cache age 0, got %d", handler.cacheAge)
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
		{"test.json", "application/json; charset=utf-8"},
		{"test.html", "text/html; charset=utf-8"},
		{"test.png", "image/png"},
		{"test.jpg", "image/jpeg"},
		{"test.svg", "image/svg+xml"},
		{"test.woff", "font/woff"},
		{"test.woff2", "font/woff2"},
		{"test.unknown", ""}, // Unknown types return empty string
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
