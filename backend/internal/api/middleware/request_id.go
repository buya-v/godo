package middleware

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

const (
	// RequestIDHeader is the header name for the request ID
	RequestIDHeader = "X-Request-ID"
	// ResponseTimeHeader is the header name for the response time
	ResponseTimeHeader = "X-Response-Time"
	// RequestIDContextKey is the context key for the request ID
	RequestIDContextKey = "request_id"
)

// RequestIDMiddleware adds a unique request ID to each request for log correlation.
// It checks for an existing X-Request-ID header and uses it if present,
// otherwise generates a new UUID.
// It also adds X-Response-Time header with the request duration.
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		// Check for existing request ID from upstream (e.g., load balancer)
		requestID := c.GetHeader(RequestIDHeader)
		if requestID == "" {
			requestID = uuid.New().String()
		}

		// Set request ID in context and response header
		c.Set(RequestIDContextKey, requestID)
		c.Header(RequestIDHeader, requestID)

		// Create a sub-logger with the request ID for this request
		logger := log.With().
			Str("request_id", requestID).
			Str("method", c.Request.Method).
			Str("path", c.Request.URL.Path).
			Logger()

		// Store logger in context for use by handlers
		c.Set("logger", logger)

		c.Next()

		// Add response time header after request is processed
		duration := time.Since(start)
		c.Header(ResponseTimeHeader, fmt.Sprintf("%dms", duration.Milliseconds()))

		// Log slow requests (> 500ms)
		if duration > 500*time.Millisecond {
			logger.Warn().
				Dur("duration", duration).
				Int("status", c.Writer.Status()).
				Msg("Slow request detected")
		}
	}
}

// GetRequestID retrieves the request ID from the gin context
func GetRequestID(c *gin.Context) string {
	if requestID, exists := c.Get(RequestIDContextKey); exists {
		if id, ok := requestID.(string); ok {
			return id
		}
	}
	return ""
}
