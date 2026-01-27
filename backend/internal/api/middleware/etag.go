package middleware

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ETagConfig holds configuration for ETag middleware
type ETagConfig struct {
	// Weak enables weak ETag validation (W/"...")
	// Weak ETags indicate semantic equivalence, not byte-for-byte equality
	Weak bool

	// MaxAge sets Cache-Control max-age in seconds (default: 0 = no cache directive)
	// For private data, this enables browser caching with revalidation
	MaxAge int

	// Private sets Cache-Control: private (default: true)
	// Private responses are user-specific and shouldn't be cached by shared caches
	Private bool

	// MinSize is the minimum response size to generate ETag (default: 0)
	// Small responses may not benefit from ETag overhead
	MinSize int

	// SkipPaths are URL paths to skip ETag generation
	SkipPaths []string

	// SkipMethods are HTTP methods to skip (default: POST, PUT, DELETE, PATCH)
	// Write operations typically shouldn't be cached
	SkipMethods []string
}

// DefaultETagConfig returns default ETag configuration
func DefaultETagConfig() ETagConfig {
	return ETagConfig{
		Weak:        false,
		MaxAge:      60, // 1 minute browser cache with revalidation
		Private:     true,
		MinSize:     100, // Skip very small responses
		SkipPaths:   []string{"/health", "/ready", "/auth"},
		SkipMethods: []string{"POST", "PUT", "DELETE", "PATCH"},
	}
}

// etagResponseWriter wraps gin.ResponseWriter to capture response body
type etagResponseWriter struct {
	gin.ResponseWriter
	body        *bytes.Buffer
	statusCode  int
	wroteHeader bool
}

func (w *etagResponseWriter) Write(b []byte) (int, error) {
	// Buffer the response body
	return w.body.Write(b)
}

func (w *etagResponseWriter) WriteHeader(code int) {
	w.statusCode = code
	w.wroteHeader = true
}

func (w *etagResponseWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

// flush writes the buffered response to the underlying writer
func (w *etagResponseWriter) flush() {
	if !w.wroteHeader {
		w.statusCode = http.StatusOK
	}
	w.ResponseWriter.WriteHeader(w.statusCode)
	w.ResponseWriter.Write(w.body.Bytes())
}

// ETagMiddleware creates a middleware that handles ETag generation and validation
func ETagMiddleware() gin.HandlerFunc {
	return ETagMiddlewareWithConfig(DefaultETagConfig())
}

// ETagMiddlewareWithConfig creates ETag middleware with custom configuration
func ETagMiddlewareWithConfig(config ETagConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip for configured methods (write operations)
		method := c.Request.Method
		for _, m := range config.SkipMethods {
			if method == m {
				c.Next()
				return
			}
		}

		// Skip for configured paths
		path := c.Request.URL.Path
		for _, p := range config.SkipPaths {
			if strings.HasPrefix(path, p) {
				c.Next()
				return
			}
		}

		// Check If-None-Match header for conditional request
		clientETag := c.GetHeader("If-None-Match")

		// Wrap response writer to capture body for ETag generation
		bodyBuffer := &bytes.Buffer{}
		writer := &etagResponseWriter{
			ResponseWriter: c.Writer,
			body:           bodyBuffer,
			statusCode:     http.StatusOK,
		}
		c.Writer = writer

		// Process request
		c.Next()

		// Only generate ETag for successful responses
		if writer.statusCode < 200 || writer.statusCode >= 300 {
			// Flush non-successful responses as-is
			writer.flush()
			return
		}

		// Skip ETag if response is too small
		bodyLen := writer.body.Len()
		if bodyLen < config.MinSize {
			writer.flush()
			return
		}

		// Generate ETag from response body hash
		hash := sha256.Sum256(writer.body.Bytes())
		etagHash := hex.EncodeToString(hash[:16]) // Use first 16 bytes (128 bits)

		var etag string
		if config.Weak {
			etag = `W/"` + etagHash + `"`
		} else {
			etag = `"` + etagHash + `"`
		}

		// Check if client's ETag matches (conditional request)
		if clientETag != "" && CheckETagMatch(clientETag, etag) {
			// Return 304 Not Modified
			writer.ResponseWriter.Header().Set("ETag", etag)
			writer.ResponseWriter.Header().Set("Cache-Control", buildCacheControl(config))
			writer.ResponseWriter.Header().Set("Vary", "Accept, Authorization")
			writer.ResponseWriter.WriteHeader(http.StatusNotModified)
			return
		}

		// Set caching headers on the underlying response writer
		writer.ResponseWriter.Header().Set("ETag", etag)

		// Set Cache-Control header
		cacheControl := buildCacheControl(config)
		if cacheControl != "" {
			writer.ResponseWriter.Header().Set("Cache-Control", cacheControl)
		}

		// Set Vary header to indicate response varies by these headers
		writer.ResponseWriter.Header().Set("Vary", "Accept, Authorization")

		// Flush the buffered response
		writer.flush()
	}
}

// ConditionalGetMiddleware handles If-None-Match validation before processing
// This middleware should be placed BEFORE ETagMiddleware for proper 304 responses
func ConditionalGetMiddleware() gin.HandlerFunc {
	config := DefaultETagConfig()

	return func(c *gin.Context) {
		// Skip for write methods
		method := c.Request.Method
		for _, m := range config.SkipMethods {
			if method == m {
				c.Next()
				return
			}
		}

		// Skip for configured paths
		path := c.Request.URL.Path
		for _, p := range config.SkipPaths {
			if strings.HasPrefix(path, p) {
				c.Next()
				return
			}
		}

		// Store client's ETag for later validation
		clientETag := c.GetHeader("If-None-Match")
		if clientETag != "" {
			c.Set("client_etag", clientETag)
		}

		// Store If-Modified-Since for time-based validation
		ifModifiedSince := c.GetHeader("If-Modified-Since")
		if ifModifiedSince != "" {
			c.Set("if_modified_since", ifModifiedSince)
		}

		c.Next()
	}
}

// buildCacheControl constructs Cache-Control header value
func buildCacheControl(config ETagConfig) string {
	var parts []string

	if config.Private {
		parts = append(parts, "private")
	}

	if config.MaxAge > 0 {
		parts = append(parts, "max-age="+strconv.Itoa(config.MaxAge))
	}

	// Always require revalidation for dynamic content
	parts = append(parts, "must-revalidate")

	return strings.Join(parts, ", ")
}

// GenerateETag creates an ETag from arbitrary data
// Can be used by handlers for custom ETag generation
func GenerateETag(data []byte, weak bool) string {
	hash := sha256.Sum256(data)
	etag := hex.EncodeToString(hash[:16])

	if weak {
		return `W/"` + etag + `"`
	}
	return `"` + etag + `"`
}

// GenerateETagFromStrings creates an ETag from multiple string values
// Useful for generating ETags from record timestamps and IDs
func GenerateETagFromStrings(values ...string) string {
	combined := strings.Join(values, "|")
	return GenerateETag([]byte(combined), false)
}

// CheckETagMatch compares client ETag with server ETag
// Returns true if they match (client has fresh copy)
func CheckETagMatch(clientETag, serverETag string) bool {
	if clientETag == "" || serverETag == "" {
		return false
	}

	// Handle wildcard
	if clientETag == "*" {
		return true
	}

	// Normalize ETags (remove weak prefix for comparison)
	clientNorm := strings.TrimPrefix(clientETag, `W/`)
	serverNorm := strings.TrimPrefix(serverETag, `W/`)

	return clientNorm == serverNorm
}

// SetNotModified sends a 304 Not Modified response
func SetNotModified(c *gin.Context, etag string) {
	c.Header("ETag", etag)
	c.Header("Cache-Control", "private, max-age=60, must-revalidate")
	c.AbortWithStatus(http.StatusNotModified)
}

// SetCacheHeaders sets standard caching headers for a response
func SetCacheHeaders(c *gin.Context, etag string, maxAge int) {
	c.Header("ETag", etag)
	c.Header("Cache-Control", "private, max-age="+strconv.Itoa(maxAge)+", must-revalidate")
	c.Header("Vary", "Accept, Authorization")
}

// SetLastModified sets Last-Modified header from a time value
func SetLastModified(c *gin.Context, t time.Time) {
	c.Header("Last-Modified", t.UTC().Format(http.TimeFormat))
}

// CheckIfModifiedSince compares If-Modified-Since header with resource time
// Returns true if resource has been modified (client should get new copy)
func CheckIfModifiedSince(c *gin.Context, resourceTime time.Time) bool {
	ifModifiedSince := c.GetHeader("If-Modified-Since")
	if ifModifiedSince == "" {
		return true // No header = always send
	}

	clientTime, err := http.ParseTime(ifModifiedSince)
	if err != nil {
		return true // Invalid header = always send
	}

	// Resource is modified if its time is after the client's cached time
	return resourceTime.After(clientTime)
}
