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
