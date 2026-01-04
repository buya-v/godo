package middleware

import (
	"bytes"
	"io"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// RequestLoggingConfig holds configuration for request logging
type RequestLoggingConfig struct {
	LogRequestBody   bool // Log request bodies
	LogResponseBody  bool // Log response bodies
	MaxBodySize      int  // Max body size to log (0 = unlimited)
	SkipPaths        []string
	SensitiveHeaders []string // Headers to redact (e.g., Authorization)
}

// DefaultRequestLoggingConfig returns sensible defaults
func DefaultRequestLoggingConfig() RequestLoggingConfig {
	return RequestLoggingConfig{
		LogRequestBody:   true,
		LogResponseBody:  true,
		MaxBodySize:      4096, // 4KB max
		SkipPaths:        []string{"/health", "/ready", "/static"},
		SensitiveHeaders: []string{"Authorization", "Cookie", "X-API-Key"},
	}
}

// bodyLogWriter wraps gin.ResponseWriter to capture response body
type bodyLogWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

func (w bodyLogWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

// RequestLoggingMiddleware logs request and response details for debugging
func RequestLoggingMiddleware(config RequestLoggingConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip logging for certain paths
		for _, skipPath := range config.SkipPaths {
			if strings.HasPrefix(c.Request.URL.Path, skipPath) {
				c.Next()
				return
			}
		}

		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery

		// Get request ID from context
		requestID := GetRequestID(c)

		// Read and restore request body
		var requestBody string
		if config.LogRequestBody && c.Request.Body != nil {
			bodyBytes, err := io.ReadAll(c.Request.Body)
			if err == nil {
				// Truncate if too large
				if config.MaxBodySize > 0 && len(bodyBytes) > config.MaxBodySize {
					requestBody = string(bodyBytes[:config.MaxBodySize]) + "... [truncated]"
				} else {
					requestBody = string(bodyBytes)
				}
				// Restore body for handlers
				c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
			}
		}

		// Prepare response body capture
		var responseBody string
		if config.LogResponseBody {
			blw := &bodyLogWriter{body: bytes.NewBufferString(""), ResponseWriter: c.Writer}
			c.Writer = blw

			c.Next()

			// Capture response body
			respBytes := blw.body.Bytes()
			if config.MaxBodySize > 0 && len(respBytes) > config.MaxBodySize {
				responseBody = string(respBytes[:config.MaxBodySize]) + "... [truncated]"
			} else {
				responseBody = string(respBytes)
			}
		} else {
			c.Next()
		}

		// Calculate duration
		duration := time.Since(start)

		// Build log event
		event := log.Debug().
			Str("request_id", requestID).
			Str("method", c.Request.Method).
			Str("path", path).
			Int("status", c.Writer.Status()).
			Dur("duration", duration).
			Str("client_ip", c.ClientIP())

		if query != "" {
			event.Str("query", query)
		}

		// Add headers (redact sensitive ones)
		headers := make(map[string]string)
		for key, values := range c.Request.Header {
			isSensitive := false
			for _, sensitive := range config.SensitiveHeaders {
				if strings.EqualFold(key, sensitive) {
					isSensitive = true
					break
				}
			}
			if isSensitive {
				headers[key] = "[REDACTED]"
			} else if len(values) > 0 {
				headers[key] = values[0]
			}
		}
		event.Interface("headers", headers)

		// Add request body
		if requestBody != "" {
			// Mask passwords in JSON
			maskedBody := maskSensitiveData(requestBody)
			event.Str("request_body", maskedBody)
		}

		// Add response body
		if responseBody != "" {
			event.Str("response_body", responseBody)
		}

		// Add errors if any
		if len(c.Errors) > 0 {
			event.Strs("errors", c.Errors.Errors())
		}

		event.Msg("HTTP request")
	}
}

// maskSensitiveData masks sensitive data in JSON strings
func maskSensitiveData(body string) string {
	// Simple password masking - in production, use proper JSON parsing
	sensitiveFields := []string{"password", "secret", "token", "api_key", "apikey"}
	result := body

	for _, field := range sensitiveFields {
		// Match patterns like "password":"value" or "password": "value"
		// This is a simple approach; production code should use JSON unmarshaling
		patterns := []string{
			`"` + field + `":"`,
			`"` + field + `": "`,
		}
		for _, pattern := range patterns {
			if idx := strings.Index(strings.ToLower(result), strings.ToLower(pattern)); idx != -1 {
				// Find the end quote
				startQuote := idx + len(pattern)
				endQuote := strings.Index(result[startQuote:], `"`)
				if endQuote != -1 {
					result = result[:startQuote] + "[REDACTED]" + result[startQuote+endQuote:]
				}
			}
		}
	}

	return result
}

// SimpleRequestLogger is a simpler request logger that just logs basic info
func SimpleRequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		c.Next()

		log.Info().
			Str("method", c.Request.Method).
			Str("path", path).
			Int("status", c.Writer.Status()).
			Dur("duration", time.Since(start)).
			Str("client_ip", c.ClientIP()).
			Msg("Request")
	}
}
