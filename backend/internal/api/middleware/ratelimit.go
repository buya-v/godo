package middleware

import (
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// isDevelopment checks if running in development or test mode
func isDevelopment() bool {
	env := os.Getenv("GO_ENV")
	return env == "development" || env == "test" || os.Getenv("GODO_DEV") == "1"
}

// RateLimiter implements a simple in-memory rate limiter
type RateLimiter struct {
	requests map[string][]time.Time
	mu       sync.RWMutex
	limit    int           // Number of requests allowed
	window   time.Duration // Time window
	cleanup  *time.Ticker
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	rl := &RateLimiter{
		requests: make(map[string][]time.Time),
		limit:    limit,
		window:   window,
		cleanup:  time.NewTicker(1 * time.Minute), // Cleanup old entries every minute
	}

	// Start cleanup goroutine
	go rl.cleanupOldEntries()

	return rl
}

// Allow checks if a request from the given key should be allowed
func (rl *RateLimiter) Allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-rl.window)

	// Get existing requests for this key
	requests, exists := rl.requests[key]
	if !exists {
		requests = []time.Time{}
	}

	// Remove old requests outside the window
	validRequests := []time.Time{}
	for _, reqTime := range requests {
		if reqTime.After(cutoff) {
			validRequests = append(validRequests, reqTime)
		}
	}

	// Check if limit exceeded
	if len(validRequests) >= rl.limit {
		return false
	}

	// Add current request
	validRequests = append(validRequests, now)
	rl.requests[key] = validRequests

	return true
}

// cleanupOldEntries removes old entries to prevent memory leaks
func (rl *RateLimiter) cleanupOldEntries() {
	for range rl.cleanup.C {
		rl.mu.Lock()
		cutoff := time.Now().Add(-rl.window)
		for key, requests := range rl.requests {
			validRequests := []time.Time{}
			for _, reqTime := range requests {
				if reqTime.After(cutoff) {
					validRequests = append(validRequests, reqTime)
				}
			}
			if len(validRequests) == 0 {
				delete(rl.requests, key)
			} else {
				rl.requests[key] = validRequests
			}
		}
		rl.mu.Unlock()
	}
}

// Stop stops the rate limiter cleanup goroutine
func (rl *RateLimiter) Stop() {
	rl.cleanup.Stop()
}

// getClientKey returns a unique key for rate limiting based on IP and user
func getClientKey(c *gin.Context) string {
	// Try to get user ID from context
	if uid, exists := c.Get("uid"); exists {
		if userID, ok := uid.(int64); ok && userID > 0 {
			return c.ClientIP() + ":user:" + string(rune(userID))
		}
	}
	// Fallback to IP only
	return c.ClientIP()
}

// RateLimitMiddleware creates a rate limiting middleware
func RateLimitMiddleware(limit int, window time.Duration) gin.HandlerFunc {
	limiter := NewRateLimiter(limit, window)

	return func(c *gin.Context) {
		key := getClientKey(c)

		if !limiter.Allow(key) {
			log.Warn().
				Str("ip", c.ClientIP()).
				Str("path", c.Request.URL.Path).
				Msg("Rate limit exceeded")

			c.JSON(http.StatusTooManyRequests, gin.H{
				"error":       "rate limit exceeded",
				"message":     "Too many requests. Please try again later.",
				"retry_after": int(window.Seconds()),
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// AuthRateLimitMiddleware creates a stricter rate limiter for authentication endpoints
func AuthRateLimitMiddleware() gin.HandlerFunc {
	if isDevelopment() {
		// Much higher limits for development/testing: 1000 requests per 5 minutes
		return RateLimitMiddleware(1000, 5*time.Minute)
	}
	// Stricter limits for production: 20 requests per 5 minutes
	// Consider: 5 requests per 15 minutes for high-security environments
	return RateLimitMiddleware(20, 5*time.Minute)
}

// APIRateLimitMiddleware creates a rate limiter for API endpoints
func APIRateLimitMiddleware() gin.HandlerFunc {
	if isDevelopment() {
		// Much higher limits for development/testing: 10000 requests per minute
		return RateLimitMiddleware(10000, 1*time.Minute)
	}
	// API limits: 100 requests per minute
	return RateLimitMiddleware(100, 1*time.Minute)
}
