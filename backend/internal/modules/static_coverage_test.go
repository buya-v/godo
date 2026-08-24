package modules

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStaticHandler_LoadStaticAsset(t *testing.T) {
	discoverer := NewDiscoverer("./test_modules")
	handler := NewStaticHandler(discoverer)

	// Create a test HTTP request
	req, err := http.NewRequest("GET", "/static/test_module/test.css", nil)
	if err != nil {
		t.Fatal(err)
	}

	// Create a response recorder
	rr := httptest.NewRecorder()

	// Serve the request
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
	expectedETag := `W/"test-etag"`
	if etag := rr.Header().Get("ETag"); etag != expectedETag {
		t.Errorf("handler returned wrong ETag: got %v want %v", etag, expectedETag)
	}
}

func TestStaticHandler_LoadNonExistentStaticAsset(t *testing.T) {
	discoverer := NewDiscoverer("./test_modules")
	handler := NewStaticHandler(discoverer)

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
