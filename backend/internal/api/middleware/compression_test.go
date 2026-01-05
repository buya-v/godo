package middleware

import (
	"testing"
)

func TestDefaultCompressionConfig(t *testing.T) {
	config := DefaultCompressionConfig()

	if config.Level != DefaultCompression {
		t.Errorf("expected Level %d, got %d", DefaultCompression, config.Level)
	}

	if config.MinLength != 1024 {
		t.Errorf("expected MinLength 1024, got %d", config.MinLength)
	}

	// Check excluded extensions
	expectedExtensions := []string{
		".png", ".gif", ".jpeg", ".jpg", ".webp", ".ico",
		".woff", ".woff2", ".ttf", ".eot",
		".zip", ".gz", ".br", ".zst",
		".mp3", ".mp4", ".webm", ".ogg",
		".pdf",
	}
	if len(config.ExcludedExtensions) != len(expectedExtensions) {
		t.Errorf("expected %d excluded extensions, got %d", len(expectedExtensions), len(config.ExcludedExtensions))
	}

	// Check excluded paths
	expectedPaths := []string{"/health", "/ready", "/metrics"}
	if len(config.ExcludedPaths) != len(expectedPaths) {
		t.Errorf("expected %d excluded paths, got %d", len(expectedPaths), len(config.ExcludedPaths))
	}
	for i, path := range expectedPaths {
		if config.ExcludedPaths[i] != path {
			t.Errorf("expected excluded path %s, got %s", path, config.ExcludedPaths[i])
		}
	}

	// Check excluded path prefixes
	if len(config.ExcludedPathPrefixes) != 1 || config.ExcludedPathPrefixes[0] != "/static/" {
		t.Errorf("expected excluded path prefix /static/, got %v", config.ExcludedPathPrefixes)
	}
}

func TestCompressionConfig_CustomValues(t *testing.T) {
	config := CompressionConfig{
		Level:              BestSpeed,
		MinLength:          2048,
		ExcludedExtensions: []string{".png"},
		ExcludedPaths:      []string{"/test"},
	}

	if config.Level != BestSpeed {
		t.Errorf("expected Level %d, got %d", BestSpeed, config.Level)
	}
	if config.MinLength != 2048 {
		t.Errorf("expected MinLength 2048, got %d", config.MinLength)
	}
}

func TestCompressionLevelConstants(t *testing.T) {
	// Verify constants are defined
	if BestSpeed != 1 {
		t.Errorf("expected BestSpeed 1, got %d", BestSpeed)
	}
	if BestCompression != 9 {
		t.Errorf("expected BestCompression 9, got %d", BestCompression)
	}
	// DefaultCompression is -1
	if DefaultCompression != -1 {
		t.Errorf("expected DefaultCompression -1, got %d", DefaultCompression)
	}
}

func TestCompression_ReturnsHandler(t *testing.T) {
	handler := Compression()
	if handler == nil {
		t.Error("expected non-nil handler from Compression()")
	}
}

func TestCompressionWithConfig_ReturnsHandler(t *testing.T) {
	config := CompressionConfig{
		Level:     BestSpeed,
		MinLength: 512,
	}
	handler := CompressionWithConfig(config)
	if handler == nil {
		t.Error("expected non-nil handler from CompressionWithConfig()")
	}
}
