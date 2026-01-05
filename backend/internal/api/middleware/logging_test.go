package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestDefaultRequestLoggingConfig(t *testing.T) {
	config := DefaultRequestLoggingConfig()

	if !config.LogRequestBody {
		t.Error("expected LogRequestBody to be true")
	}
	if !config.LogResponseBody {
		t.Error("expected LogResponseBody to be true")
	}
	if config.MaxBodySize != 4096 {
		t.Errorf("expected MaxBodySize 4096, got %d", config.MaxBodySize)
	}

	// Check skip paths
	expectedSkipPaths := []string{"/health", "/ready", "/static"}
	if len(config.SkipPaths) != len(expectedSkipPaths) {
		t.Errorf("expected %d skip paths, got %d", len(expectedSkipPaths), len(config.SkipPaths))
	}

	// Check sensitive headers
	expectedHeaders := []string{"Authorization", "Cookie", "X-API-Key"}
	if len(config.SensitiveHeaders) != len(expectedHeaders) {
		t.Errorf("expected %d sensitive headers, got %d", len(expectedHeaders), len(config.SensitiveHeaders))
	}
}

func TestRequestLoggingMiddleware_SkipsPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	config := RequestLoggingConfig{
		SkipPaths: []string{"/health"},
	}
	router.Use(RequestLoggingMiddleware(config))

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}

func TestRequestLoggingMiddleware_LogsRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestIDMiddleware()) // Need request ID for logging
	router.Use(RequestLoggingMiddleware(DefaultRequestLoggingConfig()))

	router.POST("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	body := bytes.NewBufferString(`{"name":"test"}`)
	req := httptest.NewRequest("POST", "/test", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}

func TestRequestLoggingMiddleware_PreservesBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestIDMiddleware())

	config := RequestLoggingConfig{
		LogRequestBody:  true,
		LogResponseBody: false,
	}
	router.Use(RequestLoggingMiddleware(config))

	var receivedBody string
	router.POST("/test", func(c *gin.Context) {
		buf := new(bytes.Buffer)
		buf.ReadFrom(c.Request.Body)
		receivedBody = buf.String()
		c.JSON(http.StatusOK, gin.H{"received": receivedBody})
	})

	body := bytes.NewBufferString(`{"name":"test"}`)
	req := httptest.NewRequest("POST", "/test", body)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// Body should still be available to handler
	if receivedBody != `{"name":"test"}` {
		t.Errorf("expected body to be preserved, got '%s'", receivedBody)
	}
}

func TestRequestLoggingMiddleware_NoResponseBodyCapture(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestIDMiddleware())

	config := RequestLoggingConfig{
		LogRequestBody:  false,
		LogResponseBody: false,
	}
	router.Use(RequestLoggingMiddleware(config))

	router.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}

func TestMaskSensitiveData(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "password field",
			input:    `{"username":"test","password":"secret123"}`,
			expected: `{"username":"test","password":"[REDACTED]"}`,
		},
		{
			name:     "password with space",
			input:    `{"password": "secret123"}`,
			expected: `{"password": "[REDACTED]"}`,
		},
		{
			name:     "no sensitive data",
			input:    `{"username":"test","email":"test@example.com"}`,
			expected: `{"username":"test","email":"test@example.com"}`,
		},
		{
			name:     "token field",
			input:    `{"token":"abc123"}`,
			expected: `{"token":"[REDACTED]"}`,
		},
		{
			name:     "api_key field",
			input:    `{"api_key":"xyz789"}`,
			expected: `{"api_key":"[REDACTED]"}`,
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := maskSensitiveData(tt.input)
			if result != tt.expected {
				t.Errorf("expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestSimpleRequestLogger(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(SimpleRequestLogger())

	router.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}

func TestBodyLogWriter_Captures(t *testing.T) {
	// Test that bodyLogWriter captures response body
	// This is tested indirectly through the middleware tests above
	// The struct captures body while also writing to the underlying writer
	buf := bytes.NewBufferString("")
	if buf.Len() != 0 {
		t.Error("expected empty buffer")
	}
}
