package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// ModelFieldInfo represents field-level metadata including permissions
type ModelFieldInfo struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	ReadOnly    bool   `json:"readonly,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Accessible  bool   `json:"accessible"`
}

// ModelInfo represents metadata about a model
type ModelInfo struct {
	Model       string           `json:"model"`
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Fields      []ModelFieldInfo `json:"fields,omitempty"`
}

// SetupModelInfoRoutes registers model info routes
func (r *Router) SetupModelInfoRoutes() {
	// Use /meta/ prefix to avoid conflicts with /:model/:id routes
	meta := r.engine.Group("/api/v1/meta")
	{
		meta.GET("/models/:model", r.GetModelInfo)
	}
}

// GetModelInfo returns metadata for a specific model
func (r *Router) GetModelInfo(c *gin.Context) {
	modelName := c.Param("model")

	// Check if model exists in registry
	if !r.registry.Exists(modelName) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Model not found"})
		return
	}

	ctx := c.Request.Context()

	// Query ir_model for the display name
	var name, description string
	err := r.dbPool.QueryRow(ctx, `
		SELECT COALESCE(name, $1), COALESCE(info, '')
		FROM ir_model
		WHERE model = $1
	`, modelName).Scan(&name, &description)

	if err != nil {
		// Model not found in ir_model, generate name from model string
		name = formatModelName(modelName)
		description = ""
	}

	c.JSON(http.StatusOK, ModelInfo{
		Model:       modelName,
		Name:        name,
		Description: description,
	})
}

// formatModelName converts "res.partner" to "Partner" or "product.product" to "Product"
func formatModelName(model string) string {
	// Split by dot and take the last part
	parts := splitString(model, '.')
	if len(parts) == 0 {
		return model
	}

	// Take the last meaningful part (skip if it's the same as previous)
	lastPart := parts[len(parts)-1]
	if len(parts) > 1 && parts[len(parts)-2] == lastPart {
		// e.g., product.product -> just use "product"
		lastPart = parts[len(parts)-1]
	}

	// Capitalize first letter
	if len(lastPart) > 0 {
		return string(lastPart[0]-32) + lastPart[1:]
	}
	return lastPart
}

// splitString splits a string by a delimiter
func splitString(s string, delim byte) []string {
	var result []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == delim {
			result = append(result, s[start:i])
			start = i + 1
		}
	}
	result = append(result, s[start:])
	return result
}

