package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestRequestIDMiddleware_GeneratesID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestIDMiddleware())

	router.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// Check that X-Request-ID header was set
	requestID := w.Header().Get(RequestIDHeader)
	if requestID == "" {
		t.Error("expected X-Request-ID header to be set")
	}

	// Should be a valid UUID format (36 chars with dashes)
	if len(requestID) != 36 {
		t.Errorf("expected UUID format (36 chars), got %d chars: %s", len(requestID), requestID)
	}
}

func TestRequestIDMiddleware_UsesExistingID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestIDMiddleware())

	existingID := "existing-request-id-12345"

	router.GET("/test", func(c *gin.Context) {
		// Verify the request ID was stored in context
		storedID := GetRequestID(c)
		if storedID != existingID {
			t.Errorf("expected stored ID %s, got %s", existingID, storedID)
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set(RequestIDHeader, existingID)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// Check that the same ID was echoed back
	returnedID := w.Header().Get(RequestIDHeader)
	if returnedID != existingID {
		t.Errorf("expected returned ID %s, got %s", existingID, returnedID)
	}
}

func TestRequestIDMiddleware_SetsResponseTime(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestIDMiddleware())

	router.GET("/test", func(c *gin.Context) {
		// Small delay to ensure non-zero response time
		time.Sleep(10 * time.Millisecond)
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// Check that X-Response-Time header was set
	responseTime := w.Header().Get(ResponseTimeHeader)
	if responseTime == "" {
		t.Error("expected X-Response-Time header to be set")
	}
}

func TestRequestIDMiddleware_StoresLoggerInContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestIDMiddleware())

	var loggerFound bool
	router.GET("/test", func(c *gin.Context) {
		if _, exists := c.Get("logger"); exists {
			loggerFound = true
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if !loggerFound {
		t.Error("expected logger to be stored in context")
	}
}

func TestGetRequestID_ReturnsID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set(RequestIDContextKey, "test-request-id")

	id := GetRequestID(c)
	if id != "test-request-id" {
		t.Errorf("expected 'test-request-id', got '%s'", id)
	}
}

func TestGetRequestID_ReturnsEmptyWhenNotSet(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	id := GetRequestID(c)
	if id != "" {
		t.Errorf("expected empty string, got '%s'", id)
	}
}

func TestGetRequestID_ReturnsEmptyForWrongType(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set(RequestIDContextKey, 12345) // Wrong type

	id := GetRequestID(c)
	if id != "" {
		t.Errorf("expected empty string for wrong type, got '%s'", id)
	}
}

func TestRequestIDHeader_Constants(t *testing.T) {
	if RequestIDHeader != "X-Request-ID" {
		t.Errorf("expected RequestIDHeader 'X-Request-ID', got '%s'", RequestIDHeader)
	}
	if ResponseTimeHeader != "X-Response-Time" {
		t.Errorf("expected ResponseTimeHeader 'X-Response-Time', got '%s'", ResponseTimeHeader)
	}
	if RequestIDContextKey != "request_id" {
		t.Errorf("expected RequestIDContextKey 'request_id', got '%s'", RequestIDContextKey)
	}
}
