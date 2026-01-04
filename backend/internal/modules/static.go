package modules

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// StaticHandler handles serving static files from module directories
type StaticHandler struct {
	discoverer *Discoverer
	cacheAge   time.Duration
}

// NewStaticHandler creates a new static file handler
func NewStaticHandler(discoverer *Discoverer) *StaticHandler {
	return &StaticHandler{
		discoverer: discoverer,
		cacheAge:   24 * time.Hour, // Default cache age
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

		// Set content type based on extension
		contentType := h.getContentType(filePath)
		if contentType != "" {
			c.Header("Content-Type", contentType)
		}

		// Set cache headers for production
		if h.cacheAge > 0 {
			c.Header("Cache-Control", "public, max-age="+string(rune(int(h.cacheAge.Seconds()))))
		}

		// Serve the file
		c.File(fullPath)
	}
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

// AssetManifest represents a collection of module assets for the frontend
type AssetManifest struct {
	CSS []string `json:"css"`
	JS  []string `json:"js"`
}

// GetAssetManifest returns CSS and JS files organized for the frontend
func (h *StaticHandler) GetAssetManifest() map[string]*AssetManifest {
	result := make(map[string]*AssetManifest)
	allAssets := h.GetAllModuleAssets()

	for moduleName, assets := range allAssets {
		manifest := &AssetManifest{
			CSS: []string{},
			JS:  []string{},
		}

		for _, asset := range assets {
			assetURL := "/static/" + moduleName + "/" + asset
			ext := strings.ToLower(filepath.Ext(asset))
			switch ext {
			case ".css":
				manifest.CSS = append(manifest.CSS, assetURL)
			case ".js":
				manifest.JS = append(manifest.JS, assetURL)
			}
		}

		if len(manifest.CSS) > 0 || len(manifest.JS) > 0 {
			result[moduleName] = manifest
		}
	}

	return result
}
