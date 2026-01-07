package modules

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// StaticHandler handles serving static files from module directories
type StaticHandler struct {
	discoverer *Discoverer
	cacheAge   time.Duration
	etagCache  map[string]string
	etagMu     sync.RWMutex
	isDev      bool
}

// NewStaticHandler creates a new static file handler
func NewStaticHandler(discoverer *Discoverer) *StaticHandler {
	isDev := os.Getenv("GO_ENV") != "production"
	return &StaticHandler{
		discoverer: discoverer,
		cacheAge:   24 * time.Hour, // Default cache age
		etagCache:  make(map[string]string),
		isDev:      isDev,
	}
}

// SetCacheAge sets the max-age for cache headers
func (h *StaticHandler) SetCacheAge(duration time.Duration) {
	h.cacheAge = duration
}

// ServeStatic returns a gin handler that serves static files from modules
// URL pattern: /static/<module>/<path>
// Example: /static/crm/css/styles.css -> modules/crm/static/css/styles.css
func (h *StaticHandler) ServeStatic() gin.HandlerFunc {
	return func(c *gin.Context) {
		moduleName := c.Param("module")
		filePath := c.Param("filepath")

		// Security: prevent directory traversal
		if strings.Contains(filePath, "..") {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}

		// Get module
		module, err := h.discoverer.GetModule(moduleName)
		if err != nil {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}

		// Build full path
		fullPath := filepath.Join(module.Path, "static", filePath)

		// Check if file exists
		info, err := os.Stat(fullPath)
		if err != nil || info.IsDir() {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}

		// Generate ETag based on file content hash
		etag := h.getETag(fullPath, info.ModTime())

		// Check If-None-Match header for conditional GET
		if match := c.GetHeader("If-None-Match"); match != "" {
			if match == etag {
				c.AbortWithStatus(http.StatusNotModified)
				return
			}
		}

		// Set content type based on extension
		contentType := h.getContentType(filePath)
		if contentType != "" {
			c.Header("Content-Type", contentType)
		}

		// Set ETag header
		c.Header("ETag", etag)

		// Set cache headers
		if h.isDev {
			// In development, use no-cache to always check freshness
			c.Header("Cache-Control", "no-cache, must-revalidate")
		} else if h.cacheAge > 0 {
			// In production, use long cache with ETag validation
			c.Header("Cache-Control", fmt.Sprintf("public, max-age=%d", int(h.cacheAge.Seconds())))
		}

		// Set Last-Modified header
		c.Header("Last-Modified", info.ModTime().UTC().Format(http.TimeFormat))

		// Serve the file
		c.File(fullPath)
	}
}

// getETag generates or retrieves cached ETag for a file
func (h *StaticHandler) getETag(filePath string, modTime time.Time) string {
	cacheKey := filePath + "_" + modTime.String()

	// Check cache first
	h.etagMu.RLock()
	if etag, ok := h.etagCache[cacheKey]; ok {
		h.etagMu.RUnlock()
		return etag
	}
	h.etagMu.RUnlock()

	// Generate new ETag from file content
	etag := h.computeFileHash(filePath)

	// Cache the result
	h.etagMu.Lock()
	h.etagCache[cacheKey] = etag
	h.etagMu.Unlock()

	return etag
}

// computeFileHash computes MD5 hash of file content for ETag
func (h *StaticHandler) computeFileHash(filePath string) string {
	file, err := os.Open(filePath)
	if err != nil {
		// Fallback to path-based hash on error
		hash := md5.Sum([]byte(filePath))
		return fmt.Sprintf("\"%s\"", hex.EncodeToString(hash[:]))
	}
	defer file.Close()

	hasher := md5.New()
	if _, err := io.Copy(hasher, file); err != nil {
		hash := md5.Sum([]byte(filePath))
		return fmt.Sprintf("\"%s\"", hex.EncodeToString(hash[:]))
	}

	return fmt.Sprintf("\"%s\"", hex.EncodeToString(hasher.Sum(nil)))
}

// getContentType returns the MIME type for a file extension
func (h *StaticHandler) getContentType(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "application/javascript; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".xml":
		return "application/xml; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".ico":
		return "image/x-icon"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".ttf":
		return "font/ttf"
	case ".eot":
		return "application/vnd.ms-fontobject"
	default:
		return ""
	}
}

// ListModuleAssets returns a list of static assets for a module
func (h *StaticHandler) ListModuleAssets(moduleName string) ([]string, error) {
	module, err := h.discoverer.GetModule(moduleName)
	if err != nil {
		return nil, err
	}

	staticPath := filepath.Join(module.Path, "static")
	if _, err := os.Stat(staticPath); os.IsNotExist(err) {
		return []string{}, nil
	}

	var assets []string
	err = filepath.Walk(staticPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			// Get relative path from static directory
			relPath, _ := filepath.Rel(staticPath, path)
			assets = append(assets, relPath)
		}
		return nil
	})

	return assets, err
}

// GetAllModuleAssets returns all static assets from all installed modules
func (h *StaticHandler) GetAllModuleAssets() map[string][]string {
	result := make(map[string][]string)

	for _, module := range h.discoverer.ListModules() {
		assets, err := h.ListModuleAssets(module.Name)
		if err == nil && len(assets) > 0 {
			result[module.Name] = assets
		}
	}

	return result
}

// AssetInfo represents a single asset with metadata
type AssetInfo struct {
	URL      string `json:"url"`
	Hash     string `json:"hash,omitempty"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type"`
}

// AssetManifest represents a collection of module assets for the frontend
type AssetManifest struct {
	CSS    []string     `json:"css"`
	JS     []string     `json:"js"`
	Images []AssetInfo  `json:"images,omitempty"`
	Fonts  []AssetInfo  `json:"fonts,omitempty"`
}

// GetAssetManifest returns CSS and JS files organized for the frontend
func (h *StaticHandler) GetAssetManifest() map[string]*AssetManifest {
	result := make(map[string]*AssetManifest)
	allAssets := h.GetAllModuleAssets()

	for moduleName, assets := range allAssets {
		manifest := &AssetManifest{
			CSS:    []string{},
			JS:     []string{},
			Images: []AssetInfo{},
			Fonts:  []AssetInfo{},
		}

		for _, asset := range assets {
			assetURL := "/static/" + moduleName + "/" + asset
			ext := strings.ToLower(filepath.Ext(asset))

			switch ext {
			case ".css":
				manifest.CSS = append(manifest.CSS, assetURL)
			case ".js":
				manifest.JS = append(manifest.JS, assetURL)
			case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".ico":
				info := h.getAssetInfo(moduleName, asset)
				manifest.Images = append(manifest.Images, info)
			case ".woff", ".woff2", ".ttf", ".eot", ".otf":
				info := h.getAssetInfo(moduleName, asset)
				manifest.Fonts = append(manifest.Fonts, info)
			}
		}

		if len(manifest.CSS) > 0 || len(manifest.JS) > 0 || len(manifest.Images) > 0 || len(manifest.Fonts) > 0 {
			result[moduleName] = manifest
		}
	}

	return result
}

// getAssetInfo returns detailed information about an asset
func (h *StaticHandler) getAssetInfo(moduleName, asset string) AssetInfo {
	module, err := h.discoverer.GetModule(moduleName)
	if err != nil {
		return AssetInfo{URL: "/static/" + moduleName + "/" + asset}
	}

	fullPath := filepath.Join(module.Path, "static", asset)
	info, err := os.Stat(fullPath)
	if err != nil {
		return AssetInfo{URL: "/static/" + moduleName + "/" + asset}
	}

	// Get hash for cache busting
	hash := h.getETag(fullPath, info.ModTime())
	// Remove quotes from ETag for use in URL
	hash = strings.Trim(hash, "\"")
	// Use first 8 chars for brevity
	if len(hash) > 8 {
		hash = hash[:8]
	}

	return AssetInfo{
		URL:      "/static/" + moduleName + "/" + asset,
		Hash:     hash,
		Size:     info.Size(),
		MimeType: h.getContentType(asset),
	}
}

// GetVersionedAssetURL returns an asset URL with cache-busting hash
func (h *StaticHandler) GetVersionedAssetURL(moduleName, assetPath string) string {
	module, err := h.discoverer.GetModule(moduleName)
	if err != nil {
		return "/static/" + moduleName + "/" + assetPath
	}

	fullPath := filepath.Join(module.Path, "static", assetPath)
	info, err := os.Stat(fullPath)
	if err != nil {
		return "/static/" + moduleName + "/" + assetPath
	}

	hash := h.getETag(fullPath, info.ModTime())
	hash = strings.Trim(hash, "\"")
	if len(hash) > 8 {
		hash = hash[:8]
	}

	// Return URL with hash as query parameter
	return fmt.Sprintf("/static/%s/%s?v=%s", moduleName, assetPath, hash)
}

// ClearCache clears the ETag cache (useful after module updates)
func (h *StaticHandler) ClearCache() {
	h.etagMu.Lock()
	h.etagCache = make(map[string]string)
	h.etagMu.Unlock()
}

// GetAssetStats returns statistics about static assets
func (h *StaticHandler) GetAssetStats() map[string]interface{} {
	allAssets := h.GetAllModuleAssets()

	var totalFiles int
	var totalSize int64
	typeCounts := make(map[string]int)

	for moduleName, assets := range allAssets {
		module, err := h.discoverer.GetModule(moduleName)
		if err != nil {
			continue
		}

		for _, asset := range assets {
			totalFiles++
			ext := strings.ToLower(filepath.Ext(asset))
			typeCounts[ext]++

			fullPath := filepath.Join(module.Path, "static", asset)
			if info, err := os.Stat(fullPath); err == nil {
				totalSize += info.Size()
			}
		}
	}

	return map[string]interface{}{
		"total_files":   totalFiles,
		"total_size":    totalSize,
		"total_size_mb": float64(totalSize) / (1024 * 1024),
		"by_type":       typeCounts,
		"modules":       len(allAssets),
	}
}

// formatBytes formats bytes as human readable string
func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return strconv.FormatInt(bytes, 10) + " B"
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
