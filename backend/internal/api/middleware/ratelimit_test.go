package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// helper to create a test router with a single limited endpoint
func newRateLimitedRouter(limit int, window time.Duration) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RateLimitMiddleware(limit, window))

	router.GET("/limited", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	return router
}

func TestRateLimitMiddlewareBlocksAfterLimit(t *testing.T) {
	router := newRateLimitedRouter(2, time.Second)

	req := httptest.NewRequest("GET", "/limited", nil)

	// First two requests allowed
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req.Clone(req.Context()))
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 for request %d, got %d", i+1, w.Code)
		}
	}

	// Third request should be rate limited
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req.Clone(req.Context()))

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after limit, got %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse rate limit response: %v", err)
	}

	if resp["error"] != "rate limit exceeded" {
		t.Errorf("expected error message 'rate limit exceeded', got %v", resp["error"])
	}

	if retry, ok := resp["retry_after"]; ok {
		if retry != float64(1) {
			t.Errorf("expected retry_after 1, got %v", retry)
		}
	} else {
		t.Errorf("expected retry_after in response")
	}
}

func TestRateLimitMiddlewareUsesUserKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	// Middleware to set uid from header for keying
	router.Use(func(c *gin.Context) {
		if user := c.GetHeader("X-User"); user != "" {
			if id, err := strconv.ParseInt(user, 10, 64); err == nil {
				c.Set("uid", id)
			}
		}
	})
	router.Use(RateLimitMiddleware(1, time.Minute))

	router.GET("/limited", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// User 1 first request allowed
	req1 := httptest.NewRequest("GET", "/limited", nil)
	req1.Header.Set("X-User", "1")
	w1 := httptest.NewRecorder()
	router.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 for user1 first request, got %d", w1.Code)
	}

	// User 1 second request blocked (limit=1)
	req1b := httptest.NewRequest("GET", "/limited", nil)
	req1b.Header.Set("X-User", "1")
	w1b := httptest.NewRecorder()
	router.ServeHTTP(w1b, req1b)
	if w1b.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 for user1 second request, got %d", w1b.Code)
	}

	// Different user should have independent bucket
	req2 := httptest.NewRequest("GET", "/limited", nil)
	req2.Header.Set("X-User", "2")
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200 for user2 first request, got %d", w2.Code)
	}
}

func TestRateLimitMiddlewareAllowsWithinLimit(t *testing.T) {
	router := newRateLimitedRouter(3, time.Second)

	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/limited", nil)
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 within limit, got %d at request %d", w.Code, i+1)
		}
	}
}

func TestNewRateLimiter(t *testing.T) {
	rl := NewRateLimiter(10, time.Minute)
	defer rl.Stop()

	if rl == nil {
		t.Fatal("expected non-nil rate limiter")
	}
	if rl.limit != 10 {
		t.Errorf("expected limit 10, got %d", rl.limit)
	}
	if rl.window != time.Minute {
		t.Errorf("expected window 1m, got %v", rl.window)
	}
	if rl.requests == nil {
		t.Error("expected requests map to be initialized")
	}
}

func TestRateLimiter_Allow(t *testing.T) {
	rl := NewRateLimiter(3, time.Second)
	defer rl.Stop()

	key := "test-key"

	// First 3 requests should be allowed
	for i := 0; i < 3; i++ {
		if !rl.Allow(key) {
			t.Errorf("expected request %d to be allowed", i+1)
		}
	}

	// 4th request should be denied
	if rl.Allow(key) {
		t.Error("expected 4th request to be denied")
	}
}

func TestRateLimiter_AllowDifferentKeys(t *testing.T) {
	rl := NewRateLimiter(1, time.Second)
	defer rl.Stop()

	// Each key has its own limit
	if !rl.Allow("key1") {
		t.Error("expected key1 first request to be allowed")
	}
	if !rl.Allow("key2") {
		t.Error("expected key2 first request to be allowed")
	}
	if !rl.Allow("key3") {
		t.Error("expected key3 first request to be allowed")
	}

	// Second request for each key should be denied
	if rl.Allow("key1") {
		t.Error("expected key1 second request to be denied")
	}
}

func TestRateLimiter_Stop(t *testing.T) {
	rl := NewRateLimiter(10, time.Minute)
	rl.Stop()
	// Should not panic
}

func TestRateLimiter_WindowExpiration(t *testing.T) {
	rl := NewRateLimiter(1, 50*time.Millisecond)
	defer rl.Stop()

	key := "test-key"

	// First request allowed
	if !rl.Allow(key) {
		t.Error("expected first request to be allowed")
	}

	// Second request denied
	if rl.Allow(key) {
		t.Error("expected second request to be denied")
	}

	// Wait for window to expire
	time.Sleep(60 * time.Millisecond)

	// Should be allowed again
	if !rl.Allow(key) {
		t.Error("expected request after window expiration to be allowed")
	}
}

func TestGetClientKey_WithUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/test", nil)
	c.Set("uid", int64(42))

	key := getClientKey(c)
	// Should include user ID in key
	if key == c.ClientIP() {
		t.Error("expected key to include user ID")
	}
}

func TestGetClientKey_WithoutUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/test", nil)

	key := getClientKey(c)
	// Should use IP only
	if key != c.ClientIP() {
		t.Errorf("expected key to be client IP, got %s", key)
	}
}

func TestGetClientKey_WithInvalidUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/test", nil)
	c.Set("uid", "invalid")

	key := getClientKey(c)
	// Should fallback to IP only
	if key != c.ClientIP() {
		t.Errorf("expected key to be client IP for invalid uid, got %s", key)
	}
}

func TestGetClientKey_WithZeroUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/test", nil)
	c.Set("uid", int64(0))

	key := getClientKey(c)
	// Should fallback to IP only for zero user ID
	if key != c.ClientIP() {
		t.Errorf("expected key to be client IP for zero uid, got %s", key)
	}
}

func TestAuthRateLimitMiddleware(t *testing.T) {
	// Set development mode
	t.Setenv("GO_ENV", "development")

	middleware := AuthRateLimitMiddleware()
	if middleware == nil {
		t.Error("expected non-nil middleware")
	}
}

func TestAPIRateLimitMiddleware(t *testing.T) {
	// Set development mode
	t.Setenv("GO_ENV", "development")

	middleware := APIRateLimitMiddleware()
	if middleware == nil {
		t.Error("expected non-nil middleware")
	}
}

func TestIsDevelopment(t *testing.T) {
	tests := []struct {
		name     string
		goEnv    string
		godoDev  string
		expected bool
	}{
		{"development env", "development", "", true},
		{"test env", "test", "", true},
		{"godo dev flag", "", "1", true},
		{"production", "production", "", false},
		{"empty env", "", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.goEnv != "" {
				t.Setenv("GO_ENV", tt.goEnv)
			} else {
				t.Setenv("GO_ENV", "")
			}
			if tt.godoDev != "" {
				t.Setenv("GODO_DEV", tt.godoDev)
			} else {
				t.Setenv("GODO_DEV", "")
			}

			result := isDevelopment()
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}
