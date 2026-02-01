package rest

import (
	"fmt"

	"github.com/buya-v/godo/internal/config"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
)

// SetupConfigParameterRoutes sets up routes for system parameters
func (r *Router) SetupConfigParameterRoutes() {
	api := r.engine.Group("/api/v1/config_parameter")
	{
		api.GET("", r.ListConfigParameters)
		api.GET("/:key", r.GetConfigParameter)
		api.POST("", r.SetConfigParameter)
		api.DELETE("/:key", r.DeleteConfigParameter)
	}
}

// ListConfigParameters returns all system parameters
func (r *Router) ListConfigParameters(c *gin.Context) {
	ctx := c.Request.Context()

	// Only superuser or users with specific permission can list all parameters
	if !security.IsSuperuser(ctx) {
		userID, ok := security.GetUserID(ctx)
		if !ok || userID <= 0 {
			r.respondWithError(c, 403, fmt.Errorf("access denied: must be superuser"))
			return
		}

		// Check if user has access to ir.config_parameter model
		if !r.checkPermission(ctx, c, "ir.config_parameter", security.PermRead) {
			return
		}
	}

	paramService := config.GetParameterServiceOrNil()
	if paramService == nil {
		r.respondWithError(c, 500, fmt.Errorf("parameter service not initialized"))
		return
	}

	params, err := paramService.GetAllParams(ctx)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Convert to list format
	records := make([]map[string]interface{}, 0, len(params))
	for key, value := range params {
		records = append(records, map[string]interface{}{
			"key":   key,
			"value": value,
		})
	}

	c.JSON(200, gin.H{
		"model":   "ir.config_parameter",
		"count":   len(records),
		"records": records,
	})
}

// GetConfigParameter retrieves a single parameter by key
func (r *Router) GetConfigParameter(c *gin.Context) {
	ctx := c.Request.Context()
	key := c.Param("key")

	// Check read permission
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, "ir.config_parameter", security.PermRead) {
			return
		}
	}

	paramService := config.GetParameterServiceOrNil()
	if paramService == nil {
		r.respondWithError(c, 500, fmt.Errorf("parameter service not initialized"))
		return
	}

	value, err := paramService.GetParam(ctx, key)
	if err != nil {
		r.respondWithError(c, 404, err)
		return
	}

	c.JSON(200, gin.H{
		"key":   key,
		"value": value,
	})
}

// SetConfigParameterRequest is the request body for setting a parameter
type SetConfigParameterRequest struct {
	Key   string `json:"key" binding:"required"`
	Value string `json:"value"`
}

// SetConfigParameter creates or updates a parameter
func (r *Router) SetConfigParameter(c *gin.Context) {
	ctx := c.Request.Context()

	// Only superuser can modify parameters
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, "ir.config_parameter", security.PermWrite) {
			return
		}
	}

	var req SetConfigParameterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid request: %w", err))
		return
	}

	paramService := config.GetParameterServiceOrNil()
	if paramService == nil {
		r.respondWithError(c, 500, fmt.Errorf("parameter service not initialized"))
		return
	}

	if err := paramService.SetParam(ctx, req.Key, req.Value); err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"message": "parameter set successfully",
		"key":     req.Key,
		"value":   req.Value,
	})
}

// DeleteConfigParameter removes a parameter
func (r *Router) DeleteConfigParameter(c *gin.Context) {
	ctx := c.Request.Context()
	key := c.Param("key")

	// Only superuser can delete parameters
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, "ir.config_parameter", security.PermUnlink) {
			return
		}
	}

	paramService := config.GetParameterServiceOrNil()
	if paramService == nil {
		r.respondWithError(c, 500, fmt.Errorf("parameter service not initialized"))
		return
	}

	if err := paramService.DeleteParam(ctx, key); err != nil {
		r.respondWithError(c, 404, err)
		return
	}

	c.JSON(200, gin.H{
		"message": "parameter deleted successfully",
		"key":     key,
	})
}
