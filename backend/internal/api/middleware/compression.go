package middleware

import (
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

// CompressionConfig holds configuration for response compression
type CompressionConfig struct {
	// Level is the compression level (1-9, where 9 is best compression)
	// Default: gzip.DefaultCompression (usually 6)
	Level int

	// MinLength is the minimum response size to trigger compression
	// Responses smaller than this won't be compressed
	// Default: 1024 bytes
	MinLength int

	// ExcludedExtensions are file extensions to skip compression for
	// Default: already compressed formats like .png, .gif, .jpeg, .jpg
	ExcludedExtensions []string

	// ExcludedPaths are URL paths to skip compression for
	ExcludedPaths []string

	// ExcludedPathPrefixes are URL path prefixes to skip compression for
	ExcludedPathPrefixes []string
}

// DefaultCompressionConfig returns sensible defaults for compression
func DefaultCompressionConfig() CompressionConfig {
	return CompressionConfig{
		Level:     gzip.DefaultCompression,
		MinLength: 1024, // Don't compress responses smaller than 1KB
		ExcludedExtensions: []string{
			".png", ".gif", ".jpeg", ".jpg", ".webp", ".ico",
			".woff", ".woff2", ".ttf", ".eot",
			".zip", ".gz", ".br", ".zst",
			".mp3", ".mp4", ".webm", ".ogg",
			".pdf",
		},
		ExcludedPaths: []string{
			"/health",
			"/ready",
			"/metrics",
		},
		ExcludedPathPrefixes: []string{
			"/static/", // Static files may already be compressed
		},
	}
}

// Compression returns a middleware that compresses responses using gzip
func Compression() gin.HandlerFunc {
	return CompressionWithConfig(DefaultCompressionConfig())
}

// CompressionWithConfig returns a compression middleware with custom config
func CompressionWithConfig(config CompressionConfig) gin.HandlerFunc {
	opts := []gzip.Option{
		gzip.WithExcludedExtensions(config.ExcludedExtensions),
		gzip.WithExcludedPaths(config.ExcludedPaths),
		gzip.WithExcludedPathsRegexs(config.ExcludedPathPrefixes),
	}

	return gzip.Gzip(config.Level, opts...)
}

// CompressionLevel constants for convenience
const (
	BestSpeed          = gzip.BestSpeed          // 1
	BestCompression    = gzip.BestCompression    // 9
	DefaultCompression = gzip.DefaultCompression // -1 (usually 6)
)
