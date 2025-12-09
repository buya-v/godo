package rest

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/odoo-core/platform/internal/auth"
	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/orm/computed"
	"github.com/odoo-core/platform/internal/orm/constraint"
	"github.com/odoo-core/platform/internal/orm/operations"
	"github.com/odoo-core/platform/internal/orm/registry"
	dom 	"github.com/odoo-core/platform/internal/orm/domain"
	"github.com/odoo-core/platform/internal/security"
	"github.com/rs/zerolog/log"
)

// Router sets up REST API routes
type Router struct {
	engine            *gin.Engine
	dbPool            *db.Pool
	registry          *registry.Registry
	recomputeMgr      *computed.RecomputeManager
	constraintValidator *constraint.Validator
}

// GetConstraintValidator returns the constraint validator (for registration)
func (r *Router) GetConstraintValidator() *constraint.Validator {
	return r.constraintValidator
}

// NewRouter creates a new REST router
func NewRouter(engine *gin.Engine, dbPool *db.Pool, reg *registry.Registry) *Router {
	return &Router{
		engine:            engine,
		dbPool:            dbPool,
		registry:          reg,
		recomputeMgr:      computed.NewRecomputeManager(dbPool),
		constraintValidator: constraint.NewValidator(dbPool),
	}
}

// SetupRoutes sets up all REST API routes
func (r *Router) SetupRoutes() {
	// Create API group for model operations
	// Note: /api/v1 and /api/v1/ are handled in main.go to avoid route conflicts
	api := r.engine.Group("/api/v1")
	{
		// Model operations
		api.GET("/:model", r.List)
		api.POST("/:model", r.Create)
		api.GET("/:model/:id", r.Read)
		api.PUT("/:model/:id", r.Update)
		api.DELETE("/:model/:id", r.Delete)
		api.POST("/:model/search_read", r.SearchRead)
		api.POST("/:model/call_kw/:method", r.CallMethod)
	}
}

// Info returns API information
func (r *Router) Info(c *gin.Context) {
	c.JSON(200, gin.H{
		"message": "godo API",
		"version": "1.0.0",
		"endpoints": gin.H{
			"health": "/health",
			"api_base": "/api/v1/",
			"model_list": "/api/v1/:model",
			"model_read": "/api/v1/:model/:id",
			"model_create": "POST /api/v1/:model",
			"model_update": "PUT /api/v1/:model/:id",
			"model_delete": "DELETE /api/v1/:model/:id",
			"search_read": "POST /api/v1/:model/search_read",
			"call_method": "POST /api/v1/:model/call_kw/:method",
			"jsonrpc": "POST /jsonrpc",
		},
	})
}

// List lists records
func (r *Router) List(c *gin.Context) {
	modelName := c.Param("model")
	path := c.Request.URL.Path
	
	// Handle base API endpoint
	if path == "/api/v1" || path == "/api/v1/" || modelName == "" {
		r.Info(c)
		return
	}
	
	// Get model from registry
	model, err := r.registry.Get(modelName)
	if err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}
	
	// Check read permission (defense in depth - also checked in operations.Read)
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermRead) {
		return // Error response already sent
	}
	
	// Get query parameters
	limit := 80 // Default limit
	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}
	
	offset := 0
	if offsetStr := c.Query("offset"); offsetStr != "" {
		if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
			offset = o
		}
	}
	
	orderBy := c.Query("order")
	
	// Parse domain from query (simple format: field=value)
	domain := dom.Domain{}
	for key, values := range c.Request.URL.Query() {
		if key != "limit" && key != "offset" && key != "order" && len(values) > 0 {
			domain = append(domain, []interface{}{key, "=", values[0]})
		}
	}
	
	// Search for records (permission already checked above)
	ids, err := operations.Search(ctx, r.dbPool, modelName, model.Table, domain, limit, offset, orderBy)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	
	// Read records
	records, err := operations.Read(ctx, r.dbPool, r.registry, modelName, model.Table, ids, nil)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	
	c.JSON(200, gin.H{
		"model": modelName,
		"count": len(records),
		"records": records,
	})
}

// Create creates a record
func (r *Router) Create(c *gin.Context) {
	modelName := c.Param("model")
	
	// Get model from registry
	model, err := r.registry.Get(modelName)
	if err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}
	
	// Check create permission (defense in depth - also checked in operations.Create)
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermCreate) {
		return // Error response already sent
	}
	
	// Parse request body
	var values map[string]interface{}
	if err := c.ShouldBindJSON(&values); err != nil {
		c.JSON(400, gin.H{"error": "Invalid JSON: " + err.Error()})
		return
	}
	
	// Validate password for user creation
	if modelName == "res.users" {
		password, exists := values["password"]
		if !exists || password == "" {
			c.JSON(400, gin.H{"error": "password is required for user creation"})
			return
		}
		
		// Hash the password before storing
		passwordStr, ok := password.(string)
		if !ok {
			c.JSON(400, gin.H{"error": "password must be a string"})
			return
		}
		
		hashedPassword, err := auth.HashPassword(passwordStr)
		if err != nil {
			c.JSON(500, gin.H{"error": "failed to hash password: " + err.Error()})
			return
		}
		
		values["password"] = hashedPassword
	}
	
	// Validate record
	if err := ValidateRecord(model, values); err != nil {
		c.JSON(400, gin.H{"error": "Validation failed: " + err.Error()})
		return
	}
	
	// Handle many-to-many relationships (e.g., groups_ids)
	// Extract groups_ids before validation and create
	var groupsIDs interface{}
	if groupsIDsVal, ok := values["groups_ids"]; ok {
		groupsIDs = groupsIDsVal
		delete(values, "groups_ids") // Remove from values to avoid ORM issues
	}
	
	// Create record (permission already checked above)
	id, err := operations.Create(ctx, r.dbPool, r.registry, r.recomputeMgr, r.constraintValidator, modelName, model.Table, values)
	if err != nil {
		// Check if it's a constraint validation error
		if strings.Contains(err.Error(), "constraint validation failed") {
			// Extract constraint error message
			errorMsg := err.Error()
			// Try to extract field-specific error if possible
			c.JSON(400, gin.H{
				"error": errorMsg,
				"constraint_error": true,
			})
			return
		}
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	
	// Handle many-to-many relationships (groups_ids for users)
	if groupsIDs != nil && modelName == "res.users" {
		if err := updateUserGroups(ctx, r.dbPool, id, groupsIDs); err != nil {
			// Log error but don't fail the request
			log.Error().Err(err).Msg("Failed to update user groups")
		}
	}
	
	// Read created record
	record, err := operations.ReadOne(ctx, r.dbPool, r.registry, modelName, model.Table, id, nil)
	if err != nil {
		c.JSON(500, gin.H{"error": "Record created but failed to read: " + err.Error()})
		return
	}
	
	c.JSON(201, gin.H{
		"model": modelName,
		"id": id,
		"record": record,
	})
}

// Read reads a record
func (r *Router) Read(c *gin.Context) {
	modelName := c.Param("model")
	idStr := c.Param("id")
	
	// Parse ID
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(400, gin.H{"error": "Invalid ID: " + err.Error()})
		return
	}
	
	// Get model from registry
	model, err := r.registry.Get(modelName)
	if err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}
	
	// Check read permission (defense in depth - also checked in operations.Read)
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermRead) {
		return // Error response already sent
	}
	
	// Read record (permission already checked above)
	record, err := operations.ReadOne(ctx, r.dbPool, r.registry, modelName, model.Table, id, nil)
	if err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}
	
	c.JSON(200, gin.H{
		"model": modelName,
		"id": id,
		"record": record,
	})
}

// Update updates a record
func (r *Router) Update(c *gin.Context) {
	modelName := c.Param("model")
	idStr := c.Param("id")
	
	// Parse ID
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(400, gin.H{"error": "Invalid ID: " + err.Error()})
		return
	}
	
	// Get model from registry
	model, err := r.registry.Get(modelName)
	if err != nil {
		c.JSON(404, gin.H{"error": fmt.Sprintf("model %s not found: %v", modelName, err)})
		return
	}
	
	// Check write permission (defense in depth - also checked in operations.Write)
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermWrite) {
		return // Error response already sent
	}
	
	// Parse request body
	var values map[string]interface{}
	if err := c.ShouldBindJSON(&values); err != nil {
		c.JSON(400, gin.H{"error": "Invalid JSON: " + err.Error()})
		return
	}
	
	// Remove readonly fields (id, created_at, updated_at)
	delete(values, "id")
	delete(values, "created_at")
	delete(values, "updated_at")
	
	// Hash password if updating user password
	if modelName == "res.users" {
		if password, exists := values["password"]; exists && password != "" {
			passwordStr, ok := password.(string)
			if !ok {
				c.JSON(400, gin.H{"error": "password must be a string"})
				return
			}
			
			hashedPassword, err := auth.HashPassword(passwordStr)
			if err != nil {
				c.JSON(500, gin.H{"error": "failed to hash password: " + err.Error()})
				return
			}
			
			values["password"] = hashedPassword
		}
	}
	
	// Convert boolean fields: frontend may send 0/1 instead of true/false
	values = convertBooleanFields(model, values)
	
	// Handle many-to-many relationships (e.g., groups_ids)
	// Extract groups_ids before validation and update
	var groupsIDs interface{}
	if groupsIDsVal, ok := values["groups_ids"]; ok {
		groupsIDs = groupsIDsVal
		delete(values, "groups_ids") // Remove from values to avoid ORM issues
	}
	
	// Validate record
	if err := ValidateRecord(model, values); err != nil {
		c.JSON(400, gin.H{"error": "Validation failed: " + err.Error()})
		return
	}
	
	// Update record (permission already checked above)
	err = operations.WriteOne(ctx, r.dbPool, r.registry, r.recomputeMgr, r.constraintValidator, modelName, model.Table, id, values)
	if err != nil {
		// Check if it's a constraint validation error
		if strings.Contains(err.Error(), "constraint validation failed") {
			// Extract constraint error message
			errorMsg := err.Error()
			c.JSON(400, gin.H{
				"error": errorMsg,
				"constraint_error": true,
			})
			return
		}
		c.JSON(500, gin.H{"error": fmt.Sprintf("Failed to update record: %v", err)})
		return
	}
	
	// Handle many-to-many relationships (groups_ids for users)
	if groupsIDs != nil && modelName == "res.users" {
		if err := updateUserGroups(ctx, r.dbPool, id, groupsIDs); err != nil {
			// Log error but don't fail the request
			log.Error().Err(err).Msg("Failed to update user groups")
		}
	}
	
	// Read updated record
	record, err := operations.ReadOne(ctx, r.dbPool, r.registry, modelName, model.Table, id, nil)
	if err != nil {
		c.JSON(500, gin.H{"error": "Record updated but failed to read: " + err.Error()})
		return
	}
	
	c.JSON(200, gin.H{
		"model": modelName,
		"id": id,
		"record": record,
	})
}

// Delete deletes a record
func (r *Router) Delete(c *gin.Context) {
	modelName := c.Param("model")
	idStr := c.Param("id")
	
	// Parse ID
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(400, gin.H{"error": "Invalid ID: " + err.Error()})
		return
	}
	
	// Get model from registry
	model, err := r.registry.Get(modelName)
	if err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}
	
	// Check unlink permission (defense in depth - also checked in operations.Unlink)
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermUnlink) {
		return // Error response already sent
	}
	
	// Delete record (permission already checked above)
	err = operations.UnlinkOne(ctx, r.dbPool, modelName, model.Table, id)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	
	c.JSON(200, gin.H{
		"model": modelName,
		"id": id,
		"message": "Record deleted successfully",
	})
}

// SearchRead searches and reads records
func (r *Router) SearchRead(c *gin.Context) {
	modelName := c.Param("model")
	
	// Debug: Check if model exists
	if !r.registry.Exists(modelName) {
		// Try to find similar model names
		availableModels := r.registry.List()
		// Check if there's a URL encoding issue
		decodedName := modelName
		c.JSON(404, gin.H{
			"error": fmt.Sprintf("model %s not found", modelName),
			"requested_model": modelName,
			"decoded_model": decodedName,
			"available_models": availableModels,
			"registry_count": r.registry.Count(),
		})
		return
	}
	
	// Get model from registry
	model, err := r.registry.Get(modelName)
	if err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}
	
	// Check read permission (defense in depth - also checked in operations.Read)
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermRead) {
		return // Error response already sent
	}
	
	// Parse request body
	var req struct {
		Domain  dom.Domain `json:"domain"`
		Fields  []string   `json:"fields"`
		Limit   int        `json:"limit"`
		Offset  int        `json:"offset"`
		OrderBy string     `json:"order"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		// If no body, use defaults
		req.Domain = dom.Domain{}
		req.Limit = 80
		req.Offset = 0
	}
	
	if req.Limit <= 0 {
		req.Limit = 80
	}
	
	// Search for records (permission already checked above)
	ids, err := operations.Search(ctx, r.dbPool, modelName, model.Table, req.Domain, req.Limit, req.Offset, req.OrderBy)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	
	// Read records
	records, err := operations.Read(ctx, r.dbPool, r.registry, modelName, model.Table, ids, req.Fields)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	
	c.JSON(200, gin.H{
		"model": modelName,
		"count": len(records),
		"records": records,
	})
}

// CallMethod calls a model method
func (r *Router) CallMethod(c *gin.Context) {
	model := c.Param("model")
	method := c.Param("method")
	_ = model
	_ = method
	// TODO: Implement
	c.JSON(200, gin.H{"message": "CallMethod not implemented"})
}

// checkPermission checks if the current user has permission on a model
// Returns true if permission granted, false if denied (error response sent)
func (r *Router) checkPermission(ctx context.Context, c *gin.Context, model string, permission security.Permission) bool {
	securityService, hasSecurity := security.FromContext(ctx)
	if !hasSecurity {
		// No security service - allow (development mode)
		return true
	}
	
	// Superuser bypass
	if security.IsSuperuser(ctx) {
		return true
	}
	
	userID, hasUserID := security.GetUserID(ctx)
	if !hasUserID || userID <= 0 {
		c.JSON(403, gin.H{"error": "authentication required"})
		return false
	}
	
	hasAccess, err := securityService.CheckAccess(ctx, model, permission, userID)
	if err != nil {
		log.Error().Err(err).Str("model", model).Str("permission", string(permission)).Int64("user_id", userID).Msg("Failed to check access")
		c.JSON(500, gin.H{"error": "failed to check permissions"})
		return false
	}
	
	if !hasAccess {
		// Log access denied via structured logger
		log.Warn().
			Int64("user_id", userID).
			Str("model", model).
			Str("permission", string(permission)).
			Str("ip", c.ClientIP()).
			Str("user_agent", c.Request.UserAgent()).
			Msg("Access denied")
		
		c.JSON(403, gin.H{
			"error": fmt.Sprintf("access denied: no %s permission on model %s", permission, model),
		})
		return false
	}
	
	return true
}

// updateUserGroups updates the many-to-many relationship between users and groups
func updateUserGroups(ctx context.Context, dbPool *db.Pool, userID int64, groupsIDs interface{}) error {
	// Parse groups_ids - can be PostgreSQL array string format: {1,2,3} or array
	var groupIDs []int64
	
	switch v := groupsIDs.(type) {
	case string:
		// Parse PostgreSQL array format: {1,2,3}
		if len(v) > 2 && v[0] == '{' && v[len(v)-1] == '}' {
			idsStr := v[1 : len(v)-1]
			if idsStr != "" {
				parts := strings.Split(idsStr, ",")
				for _, part := range parts {
					part = strings.TrimSpace(part)
					if part != "" {
						var id int64
						if _, err := fmt.Sscanf(part, "%d", &id); err == nil {
							groupIDs = append(groupIDs, id)
						}
					}
				}
			}
		}
	case []interface{}:
		// Array format
		for _, item := range v {
			switch id := item.(type) {
			case int:
				groupIDs = append(groupIDs, int64(id))
			case int64:
				groupIDs = append(groupIDs, id)
			case float64:
				groupIDs = append(groupIDs, int64(id))
			}
		}
	case []int64:
		groupIDs = v
	case nil:
		// No groups - just clear existing
		groupIDs = []int64{}
	}
	
	// Delete existing group assignments
	_, err := dbPool.Exec(ctx, "DELETE FROM res_groups_users_rel WHERE uid = $1", userID)
	if err != nil {
		return fmt.Errorf("failed to delete existing group assignments: %w", err)
	}
	
	// Insert new group assignments
	if len(groupIDs) > 0 {
		// Use a transaction or batch insert
		for _, groupID := range groupIDs {
			// Check if group exists
			var exists bool
			err := dbPool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM res_groups WHERE id = $1)", groupID).Scan(&exists)
			if err != nil {
				log.Warn().Int64("group_id", groupID).Msg("Failed to check if group exists, skipping")
				continue
			}
			if !exists {
				log.Warn().Int64("group_id", groupID).Msg("Group does not exist, skipping")
				continue
			}
			
			// Insert assignment
			_, err = dbPool.Exec(ctx, "INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2) ON CONFLICT DO NOTHING", userID, groupID)
			if err != nil {
				log.Warn().Err(err).Int64("group_id", groupID).Msg("Failed to assign group to user")
				// Continue with other groups
			}
		}
	}
	
	return nil
}

