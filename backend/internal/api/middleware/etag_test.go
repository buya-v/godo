package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestGenerateETag(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		weak     bool
		wantWeak bool
	}{
		{
			name:     "strong etag",
			data:     []byte("test data"),
			weak:     false,
			wantWeak: false,
		},
		{
			name:     "weak etag",
			data:     []byte("test data"),
			weak:     true,
			wantWeak: true,
		},
		{
			name:     "empty data",
			data:     []byte{},
			weak:     false,
			wantWeak: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			etag := GenerateETag(tt.data, tt.weak)

			// Check format
			if tt.wantWeak {
				if etag[:3] != `W/"` {
					t.Errorf("expected weak ETag prefix W/\", got %s", etag[:3])
				}
			} else {
				if etag[0] != '"' {
					t.Errorf("expected strong ETag to start with \", got %c", etag[0])
				}
			}

			// Check it ends with quote
			if etag[len(etag)-1] != '"' {
				t.Errorf("expected ETag to end with \", got %c", etag[len(etag)-1])
			}
		})
	}
}

func TestGenerateETagFromStrings(t *testing.T) {
	tests := []struct {
		name   string
		values []string
	}{
		{
			name:   "single value",
			values: []string{"test"},
		},
		{
			name:   "multiple values",
			values: []string{"model", "123", "2024-01-15T10:30:00Z"},
		},
		{
			name:   "empty values",
			values: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			etag := GenerateETagFromStrings(tt.values...)

			// Should be a valid ETag format
			if len(etag) < 3 {
				t.Errorf("ETag too short: %s", etag)
			}
			if etag[0] != '"' || etag[len(etag)-1] != '"' {
				t.Errorf("ETag should be quoted: %s", etag)
			}
		})
	}
}

func TestGenerateETagConsistency(t *testing.T) {
	data := []byte("consistent test data")

	etag1 := GenerateETag(data, false)
	etag2 := GenerateETag(data, false)

	if etag1 != etag2 {
		t.Errorf("ETags should be consistent for same data: %s vs %s", etag1, etag2)
	}
}

func TestGenerateETagDifferentData(t *testing.T) {
	etag1 := GenerateETag([]byte("data 1"), false)
	etag2 := GenerateETag([]byte("data 2"), false)

	if etag1 == etag2 {
		t.Errorf("ETags should be different for different data: %s vs %s", etag1, etag2)
	}
}

func TestCheckETagMatch(t *testing.T) {
	tests := []struct {
		name       string
		clientETag string
		serverETag string
		wantMatch  bool
	}{
		{
			name:       "exact match",
			clientETag: `"abc123"`,
			serverETag: `"abc123"`,
			wantMatch:  true,
		},
		{
			name:       "no match",
			clientETag: `"abc123"`,
			serverETag: `"xyz789"`,
			wantMatch:  false,
		},
		{
			name:       "wildcard match",
			clientETag: "*",
			serverETag: `"abc123"`,
			wantMatch:  true,
		},
		{
			name:       "weak to strong match",
			clientETag: `W/"abc123"`,
			serverETag: `"abc123"`,
			wantMatch:  true,
		},
		{
			name:       "strong to weak match",
			clientETag: `"abc123"`,
			serverETag: `W/"abc123"`,
			wantMatch:  true,
		},
		{
			name:       "both weak match",
			clientETag: `W/"abc123"`,
			serverETag: `W/"abc123"`,
			wantMatch:  true,
		},
		{
			name:       "empty client",
			clientETag: "",
			serverETag: `"abc123"`,
			wantMatch:  false,
		},
		{
			name:       "empty server",
			clientETag: `"abc123"`,
			serverETag: "",
			wantMatch:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CheckETagMatch(tt.clientETag, tt.serverETag)
			if got != tt.wantMatch {
				t.Errorf("CheckETagMatch(%q, %q) = %v, want %v",
					tt.clientETag, tt.serverETag, got, tt.wantMatch)
			}
		})
	}
}

func TestCheckIfModifiedSince(t *testing.T) {
	now := time.Now().UTC()
	past := now.Add(-1 * time.Hour)
	future := now.Add(1 * time.Hour)

	tests := []struct {
		name         string
		header       string
		resourceTime time.Time
		wantModified bool
	}{
		{
			name:         "no header",
			header:       "",
			resourceTime: now,
			wantModified: true,
		},
		{
			name:         "resource newer",
			header:       past.Format(http.TimeFormat),
			resourceTime: now,
			wantModified: true,
		},
		{
			name:         "resource older",
			header:       future.Format(http.TimeFormat),
			resourceTime: now,
			wantModified: false,
		},
		{
			name:         "invalid header",
			header:       "not a date",
			resourceTime: now,
			wantModified: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", "/test", nil)
			if tt.header != "" {
				c.Request.Header.Set("If-Modified-Since", tt.header)
			}

			got := CheckIfModifiedSince(c, tt.resourceTime)
			if got != tt.wantModified {
				t.Errorf("CheckIfModifiedSince() = %v, want %v", got, tt.wantModified)
			}
		})
	}
}

func TestSetNotModified(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/test", nil)

	etag := `"test123"`
	SetNotModified(c, etag)

	// Check status
	if w.Code != http.StatusNotModified {
		t.Errorf("expected status 304, got %d", w.Code)
	}

	// Check ETag header
	if got := w.Header().Get("ETag"); got != etag {
		t.Errorf("expected ETag %s, got %s", etag, got)
	}

	// Check Cache-Control header
	cacheControl := w.Header().Get("Cache-Control")
	if cacheControl == "" {
		t.Error("expected Cache-Control header")
	}
}

func TestSetCacheHeaders(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/test", nil)

	etag := `"test456"`
	SetCacheHeaders(c, etag, 300)

	// Check ETag
	if got := w.Header().Get("ETag"); got != etag {
		t.Errorf("expected ETag %s, got %s", etag, got)
	}

	// Check Cache-Control
	cacheControl := w.Header().Get("Cache-Control")
	if cacheControl == "" {
		t.Error("expected Cache-Control header")
	}
	if !contains(cacheControl, "max-age=300") {
		t.Errorf("expected max-age=300 in Cache-Control, got %s", cacheControl)
	}

	// Check Vary
	vary := w.Header().Get("Vary")
	if vary == "" {
		t.Error("expected Vary header")
	}
}

func TestSetLastModified(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/test", nil)

	testTime := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	SetLastModified(c, testTime)

	lastModified := w.Header().Get("Last-Modified")
	if lastModified == "" {
		t.Error("expected Last-Modified header")
	}

	// Parse and verify
	parsed, err := http.ParseTime(lastModified)
	if err != nil {
		t.Errorf("invalid Last-Modified format: %v", err)
	}
	if !parsed.Equal(testTime) {
		t.Errorf("Last-Modified time mismatch: got %v, want %v", parsed, testTime)
	}
}

func TestDefaultETagConfig(t *testing.T) {
	config := DefaultETagConfig()

	if config.MaxAge <= 0 {
		t.Error("expected positive MaxAge")
	}
	if !config.Private {
		t.Error("expected Private to be true by default")
	}
	if len(config.SkipMethods) == 0 {
		t.Error("expected SkipMethods to have defaults")
	}
	if len(config.SkipPaths) == 0 {
		t.Error("expected SkipPaths to have defaults")
	}
}

func TestBuildCacheControl(t *testing.T) {
	tests := []struct {
		name     string
		config   ETagConfig
		contains []string
	}{
		{
			name: "private with max-age",
			config: ETagConfig{
				Private: true,
				MaxAge:  300,
			},
			contains: []string{"private", "max-age=300", "must-revalidate"},
		},
		{
			name: "public with max-age",
			config: ETagConfig{
				Private: false,
				MaxAge:  600,
			},
			contains: []string{"max-age=600", "must-revalidate"},
		},
		{
			name: "no max-age",
			config: ETagConfig{
				Private: true,
				MaxAge:  0,
			},
			contains: []string{"private", "must-revalidate"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := buildCacheControl(tt.config)

			for _, want := range tt.contains {
				if !contains(result, want) {
					t.Errorf("expected %q in Cache-Control %q", want, result)
				}
			}
		})
	}
}

func TestETagMiddleware(t *testing.T) {
	router := gin.New()
	router.Use(ETagMiddleware())

	// Use a larger response to ensure it meets MinSize threshold
	router.GET("/test", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message": "hello world this is a longer response to meet minimum size",
			"data":    []string{"item1", "item2", "item3", "item4", "item5"},
			"count":   100,
		})
	})

	// First request
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	// Debug: print all headers
	t.Logf("Response headers: %v", w.Header())
	t.Logf("Response body length: %d", w.Body.Len())

	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Error("expected ETag header in response")
	}

	cacheControl := w.Header().Get("Cache-Control")
	if cacheControl == "" {
		t.Error("expected Cache-Control header")
	}
}

func TestETagMiddlewareSkipsWriteMethods(t *testing.T) {
	router := gin.New()
	router.Use(ETagMiddleware())

	router.POST("/test", func(c *gin.Context) {
		c.JSON(201, gin.H{"id": 1})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/test", nil)
	router.ServeHTTP(w, req)

	// POST should not have ETag (middleware skips write methods)
	etag := w.Header().Get("ETag")
	if etag != "" {
		t.Error("POST should not have ETag header")
	}
}

func TestETagMiddlewareSkipsPaths(t *testing.T) {
	router := gin.New()
	router.Use(ETagMiddleware())

	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/health", nil)
	router.ServeHTTP(w, req)

	// Health endpoint should not have ETag (in skip paths)
	etag := w.Header().Get("ETag")
	if etag != "" {
		t.Error("/health should not have ETag header")
	}
}

func TestETagMiddleware304NotModified(t *testing.T) {
	router := gin.New()
	router.Use(ETagMiddleware())

	// Use a larger response to meet MinSize threshold
	router.GET("/test", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message": "hello world this is a longer response to meet minimum size",
			"data":    []string{"item1", "item2", "item3", "item4", "item5"},
			"count":   100,
		})
	})

	// First request to get ETag
	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest("GET", "/test", nil)
	router.ServeHTTP(w1, req1)

	etag := w1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag header in first response")
	}

	// Second request with If-None-Match
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/test", nil)
	req2.Header.Set("If-None-Match", etag)
	router.ServeHTTP(w2, req2)

	// Should return 304 Not Modified
	if w2.Code != http.StatusNotModified {
		t.Errorf("expected status 304, got %d", w2.Code)
	}

	// Body should be empty for 304
	if w2.Body.Len() > 0 {
		t.Errorf("expected empty body for 304, got %d bytes", w2.Body.Len())
	}
}

func TestETagMiddlewareWildcardMatch(t *testing.T) {
	router := gin.New()
	router.Use(ETagMiddleware())

	router.GET("/test", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message": "hello world this is a longer response to meet minimum size",
			"data":    []string{"item1", "item2", "item3", "item4", "item5"},
		})
	})

	// Request with wildcard If-None-Match
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("If-None-Match", "*")
	router.ServeHTTP(w, req)

	// Wildcard should match any ETag, returning 304
	if w.Code != http.StatusNotModified {
		t.Errorf("expected status 304 for wildcard, got %d", w.Code)
	}
}

// Helper function
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
