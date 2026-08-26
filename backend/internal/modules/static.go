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
	discoverer   *Discoverer
	cacheAge     time.Duration
	etagCache    map[string]string
	etagMu       sync.RWMutex
	contentCache map[string][]byte
	contentMu    sync.RWMutex
	isDev        bool
}

// NewStaticHandler creates a new static file handler
func NewStaticHandler(discoverer *Discoverer) *StaticHandler {
	isDev := os.Getenv("GO_ENV") != "production"
	return &StaticHandler{
		discoverer:   discoverer,
		cacheAge:     24 * time.Hour, // Default cache age
		etagCache:    make(map[string]string),
		contentCache: make(map[string][]byte),
		isDev:        isDev,
	}
}

// SetCacheAge sets the max-age for cache headers
func (h *StaticHandler) SetCacheAge(duration time.Duration) {
	h.cacheAge = duration
}

// GetCacheAge returns the current cache max-age duration
func (h *StaticHandler) GetCacheAge() time.Duration {
	return h.cacheAge
}

// SetDev toggles development mode for caching behavior
func (h *StaticHandler) SetDev(isDev bool) {
	h.isDev = isDev
}

// IsDev returns whether development mode is active
func (h *StaticHandler) IsDev() bool {
	return h.isDev
}

// LoadStaticAsset loads a static asset from a module and caches it in memory
func (h *StaticHandler) LoadStaticAsset(moduleName, assetPath string) ([]byte, string, error) {
	// Security: prevent directory traversal
	if strings.Contains(assetPath, "..") || strings.Contains(moduleName, "..") {
		return nil, "", fmt.Errorf("invalid asset path: directory traversal not allowed")
	}

	module, err := h.discoverer.GetModule(moduleName)
	if err != nil {
		return nil, "", err
	}

	fullPath := filepath.Join(module.Path, "static", assetPath)
	if info, err := os.Stat(fullPath); err != nil || info.IsDir() {
		// Try fallback path directly under module path
		altPath := filepath.Join(module.Path, assetPath)
		if altInfo, altErr := os.Stat(altPath); altErr == nil && !altInfo.IsDir() {
			fullPath = altPath
		} else {
			return nil, "", fmt.Errorf("asset %s not found in module %s", assetPath, moduleName)
		}
	}

	cacheKey := moduleName + ":" + assetPath
	h.contentMu.RLock()
	if content, ok := h.contentCache[cacheKey]; ok {
		h.contentMu.RUnlock()
		return content, h.getContentType(assetPath), nil
	}
	h.contentMu.RUnlock()

	content, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read asset file: %w", err)
	}

	h.contentMu.Lock()
	if h.contentCache == nil {
		h.contentCache = make(map[string][]byte)
	}
	h.contentCache[cacheKey] = content
	h.contentMu.Unlock()

	return content, h.getContentType(assetPath), nil
}

// LoadModuleAssets loads and caches all static assets for a given module
func (h *StaticHandler) LoadModuleAssets(moduleName string) (map[string][]byte, error) {
	assets, err := h.ListModuleAssets(moduleName)
	if err != nil {
		return nil, err
	}

	result := make(map[string][]byte)
	for _, asset := range assets {
		content, _, err := h.LoadStaticAsset(moduleName, asset)
		if err != nil {
			return nil, err
		}
		result[asset] = content
	}

	return result, nil
}

// PreloadAssets loads and caches all static assets for all discovered modules
func (h *StaticHandler) PreloadAssets() error {
	for _, module := range h.discoverer.ListModules() {
		if _, err := h.LoadModuleAssets(module.Name); err != nil {
			return err
		}
	}
	return nil
}

// ServeHTTP implements http.Handler for StaticHandler
func (h *StaticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse URL pattern: /static/:module/*filepath
	path := strings.TrimPrefix(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	if len(parts) < 3 || parts[0] != "static" {
		http.NotFound(w, r)
		return
	}

	moduleName := parts[1]
	filePath := strings.Join(parts[2:], "/")

	// Security: prevent directory traversal
	if strings.Contains(filePath, "..") || strings.Contains(moduleName, "..") {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	// Get module
	module, err := h.discoverer.GetModule(moduleName)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// Build full path
	fullPath := filepath.Join(module.Path, "static", filePath)
	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		// Try fallback path directly under module path
		altPath := filepath.Join(module.Path, filePath)
		if altInfo, altErr := os.Stat(altPath); altErr == nil && !altInfo.IsDir() {
			fullPath = altPath
			info = altInfo
		} else {
			http.NotFound(w, r)
			return
		}
	}

	// Generate ETag based on file content hash
	etag := h.getETag(fullPath, info.ModTime())

	// Set content type based on extension
	contentType := h.getContentType(filePath)
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}

	// Set ETag header
	w.Header().Set("ETag", etag)

	// Set Last-Modified header
	lastModified := info.ModTime().UTC().Format(http.TimeFormat)
	w.Header().Set("Last-Modified", lastModified)

	// Set Vary and Accept-Ranges headers
	w.Header().Set("Vary", "Accept-Encoding")
	w.Header().Set("Accept-Ranges", "bytes")

	// Set cache headers
	if h.isDev {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
	} else if h.cacheAge > 0 {
		w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", int(h.cacheAge.Seconds())))
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}

	// Check conditional headers: If-None-Match
	if match := r.Header.Get("If-None-Match"); match != "" {
		cleanMatch := strings.TrimPrefix(match, "W/")
		cleanETag := strings.TrimPrefix(etag, "W/")
		if match == etag || cleanMatch == cleanETag || match == "*" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}

	// Check conditional headers: If-Modified-Since
	if ifModSince := r.Header.Get("If-Modified-Since"); ifModSince != "" {
		if t, err := http.ParseTime(ifModSince); err == nil {
			if !info.ModTime().UTC().Truncate(time.Second).After(t.UTC().Truncate(time.Second)) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
	}

	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Read and serve content (from cache if available)
	cacheKey := moduleName + ":" + filePath
	h.contentMu.RLock()
	cachedContent, hasCached := h.contentCache[cacheKey]
	h.contentMu.RUnlock()

	if hasCached {
		w.WriteHeader(http.StatusOK)
		w.Write(cachedContent)
		return
	}

	// Read from disk and populate cache
	content, err := os.ReadFile(fullPath)
	if err != nil {
		http.Error(w, "Failed to read file", http.StatusInternalServerError)
		return
	}

	h.contentMu.Lock()
	if h.contentCache == nil {
		h.contentCache = make(map[string][]byte)
	}
	h.contentCache[cacheKey] = content
	h.contentMu.Unlock()

	w.WriteHeader(http.StatusOK)
	w.Write(content)
}

// ServeStatic returns a gin handler that serves static files from modules
// URL pattern: /static/<module>/<path>
// Example: /static/crm/css/styles.css -> modules/crm/static/css/styles.css
func (h *StaticHandler) ServeStatic() gin.HandlerFunc {
	return func(c *gin.Context) {
		moduleName := c.Param("module")
		filePath := c.Param("filepath")

		// Strip leading slash if Gin provided it
		filePath = strings.TrimPrefix(filePath, "/")

		// Security: prevent directory traversal
		if strings.Contains(filePath, "..") || strings.Contains(moduleName, "..") {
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
			// Fallback path
			altPath := filepath.Join(module.Path, filePath)
			if altInfo, altErr := os.Stat(altPath); altErr == nil && !altInfo.IsDir() {
				fullPath = altPath
				info = altInfo
			} else {
				c.AbortWithStatus(http.StatusNotFound)
				return
			}
		}

		// Generate ETag based on file content hash
		etag := h.getETag(fullPath, info.ModTime())

		// Set content type based on extension
		contentType := h.getContentType(filePath)
		if contentType != "" {
			c.Header("Content-Type", contentType)
		}

		// Set ETag header
		c.Header("ETag", etag)

		// Set Last-Modified header
		lastModified := info.ModTime().UTC().Format(http.TimeFormat)
		c.Header("Last-Modified", lastModified)

		// Set Vary and Accept-Ranges headers
		c.Header("Vary", "Accept-Encoding")
		c.Header("Accept-Ranges", "bytes")

		// Set cache headers
		if h.isDev {
			// In development, use no-cache to always check freshness
			c.Header("Cache-Control", "no-cache, must-revalidate")
		} else if h.cacheAge > 0 {
			// In production, use long cache with ETag validation
			c.Header("Cache-Control", fmt.Sprintf("public, max-age=%d", int(h.cacheAge.Seconds())))
		} else {
			c.Header("Cache-Control", "no-cache")
		}

		// Check If-None-Match header for conditional GET
		if match := c.GetHeader("If-None-Match"); match != "" {
			cleanMatch := strings.TrimPrefix(match, "W/")
			cleanETag := strings.TrimPrefix(etag, "W/")
			if match == etag || cleanMatch == cleanETag || match == "*" {
				c.AbortWithStatus(http.StatusNotModified)
				return
			}
		}

		// Check If-Modified-Since header
		if ifModSince := c.GetHeader("If-Modified-Since"); ifModSince != "" {
			if t, err := http.ParseTime(ifModSince); err == nil {
				if !info.ModTime().UTC().Truncate(time.Second).After(t.UTC().Truncate(time.Second)) {
					c.AbortWithStatus(http.StatusNotModified)
					return
				}
			}
		}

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
	if h.etagCache == nil {
		h.etagCache = make(map[string]string)
	}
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
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".json", ".map":
		return "application/json; charset=utf-8"
	case ".html", ".htm":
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
	case ".webp":
		return "image/webp"
	case ".ico":
		return "image/x-icon"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	case ".eot":
		return "application/vnd.ms-fontobject"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".pdf":
		return "application/pdf"
	case ".wasm":
		return "application/wasm"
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
	CSS    []string    `json:"css"`
	JS     []string    `json:"js"`
	Images []AssetInfo `json:"images,omitempty"`
	Fonts  []AssetInfo `json:"fonts,omitempty"`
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
			case ".js", ".mjs":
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

// GetAssetInfo returns detailed information about an asset
func (h *StaticHandler) GetAssetInfo(moduleName, asset string) AssetInfo {
	return h.getAssetInfo(moduleName, asset)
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
		altPath := filepath.Join(module.Path, asset)
		if altInfo, altErr := os.Stat(altPath); altErr == nil && !altInfo.IsDir() {
			fullPath = altPath
			info = altInfo
		} else {
			return AssetInfo{URL: "/static/" + moduleName + "/" + asset}
		}
	}

	// Get hash for cache busting
	hash := h.getETag(fullPath, info.ModTime())
	// Remove quotes from ETag for use in URL
	hash = strings.Trim(hash, "\"")
	hash = strings.TrimPrefix(hash, "W/")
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
		altPath := filepath.Join(module.Path, assetPath)
		if altInfo, altErr := os.Stat(altPath); altErr == nil && !altInfo.IsDir() {
			fullPath = altPath
			info = altInfo
		} else {
			return "/static/" + moduleName + "/" + assetPath
		}
	}

	hash := h.getETag(fullPath, info.ModTime())
	hash = strings.Trim(hash, "\"")
	hash = strings.TrimPrefix(hash, "W/")
	if len(hash) > 8 {
		hash = hash[:8]
	}

	// Return URL with hash as query parameter
	return fmt.Sprintf("/static/%s/%s?v=%s", moduleName, assetPath, hash)
}

// ClearCache clears both ETag and content caches (useful after module updates)
func (h *StaticHandler) ClearCache() {
	h.etagMu.Lock()
	h.etagCache = make(map[string]string)
	h.etagMu.Unlock()

	h.contentMu.Lock()
	h.contentCache = make(map[string][]byte)
	h.contentMu.Unlock()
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
