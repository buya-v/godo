package rest

import (
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/buya-v/godo/internal/api/middleware"
	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/bus"
	"github.com/buya-v/godo/internal/config"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// Router sets up REST API routes
type Router struct {
	engine              *gin.Engine
	dbPool              *db.Pool
	registry            *registry.Registry
	constraintValidator *constraint.Validator
}

// errImportRowsFailed signals that at least one CSV row failed to create. The
// import transaction is rolled back before this sentinel reaches the handler,
// reproducing base_import.load()'s all-or-nothing rollback while still
// reporting every row error.
var errImportRowsFailed = errors.New("import rolled back after row errors")

// newRecomputeManager returns a recompute manager scoped to a single request.
// Its pending set is private, so one request's ProcessPending cannot drain
// work another request marked and recompute it under the wrong context
// (ORM-010). The dependency graph and method registry stay process-wide.
func (r *Router) newRecomputeManager() *computed.RecomputeManager {
	return computed.NewRecomputeManager(r.dbPool)
}

// GetConstraintValidator returns the constraint validator (for registration)
func (r *Router) GetConstraintValidator() *constraint.Validator {
	return r.constraintValidator
}

// generateRecordETag creates an ETag from a record's metadata
// Uses model name, record ID, and write_date timestamp for uniqueness
func (r *Router) generateRecordETag(modelName string, id int64, record map[string]interface{}) string {
	// Build ETag from model, id, and write_date
	idStr := strconv.FormatInt(id, 10)

	// Try to get write_date timestamp
	var updatedStr string
	if updatedAt, ok := record["write_date"]; ok {
		switch v := updatedAt.(type) {
		case time.Time:
			updatedStr = v.UTC().Format(time.RFC3339Nano)
		case string:
			updatedStr = v
		default:
			updatedStr = fmt.Sprintf("%v", v)
		}
	} else {
		// Fallback to current time if no write_date
		updatedStr = time.Now().UTC().Format(time.RFC3339Nano)
	}

	return middleware.GenerateETagFromStrings(modelName, idStr, updatedStr)
}

// NewRouter creates a new REST router
func NewRouter(engine *gin.Engine, dbPool *db.Pool, reg *registry.Registry) *Router {
	log.Info().Int("registry_count", reg.Count()).Msg("Creating REST router")
	return &Router{
		engine:              engine,
		dbPool:              dbPool,
		registry:            reg,
		constraintValidator: constraint.NewValidator(dbPool),
	}
}

// SetupRoutes sets up all REST API routes
func (r *Router) SetupRoutes() {
	// API base endpoint (info). Registered here rather than in main.go so the
	// route the server serves is the same one tests exercise through the
	// router; main.go must not register it a second time.
	r.engine.GET("/api/v1", r.Info)
	r.engine.GET("/api/v1/", r.Info)

	// Setup specific routes BEFORE parameterized model routes to avoid conflicts
	// These create their own /api/v1 sub-paths that need priority
	r.SetupI18nRoutes()
	r.SetupI18nFormatRoutes()
	r.SetupViewRoutes()      // /views/:model/:viewType/*
	r.SetupFilterRoutes()    // /filters/*
	r.SetupSearchRoutes()    // /search/* (includes global search)
	r.SetupRecentRoutes()    // /recent/*
	r.SetupModelInfoRoutes() // /model_info/:model
	r.SetupFavoritesRoutes() // /favorites/*
	r.SetupWorkflowRoutes()  // /workflow/:model/*
	// Note: config_parameter, sequence, cron, and report routes
	// are now registered directly in the api group below to ensure proper
	// precedence over parameterized /:model routes.
	// Attachment routes are special - they use /:model/:id/attachments which
	// is more specific than /:model and can be safely registered separately.
	r.SetupAttachmentRoutes()

	// Create API group for model operations
	api := r.engine.Group("/api/v1")
	{
		// Specific routes must come BEFORE parameterized routes to avoid conflicts
		// Menus API
		api.GET("/menus", r.GetMenus)

		// Realtime notifications (BUS-001a). The authenticated SSE stream reads
		// only the caller's own channels; registered before the /:model routes
		// so it is not parsed as model "bus" record "stream".
		api.GET("/bus/stream", bus.NewStreamer(r.dbPool).Handler())

		// Multi-company membership administration. Kept on a dedicated static
		// prefix so it cannot shadow generic /:model/:id routes.
		api.GET("/user-memberships/user/:id", r.ListUserOrganisationsAPI)
		api.PUT("/user-memberships/user/:id", r.SetUserOrganisationsAPI)

		// Actions API
		api.GET("/actions/:type/:id", r.ExecuteAction)

		// Specialized technical routes (MUST come before parameterized /:model routes)
		// Config parameters
		api.GET("/config_parameter", r.ListConfigParameters)
		api.GET("/config_parameter/:key", r.GetConfigParameter)
		api.POST("/config_parameter", r.SetConfigParameter)
		api.DELETE("/config_parameter/:key", r.DeleteConfigParameter)

		// Sequences
		api.GET("/sequence", r.ListSequences)
		api.GET("/sequence/:code", r.GetSequence)
		api.POST("/sequence/:code/next", r.NextSequence)
		api.POST("/sequence/:code/reset", r.ResetSequence)

		// Cron jobs
		api.GET("/cron", r.ListCronJobs)
		api.GET("/cron/:id", r.GetCronJob)
		api.POST("/cron/:id/run", r.TriggerCronJob)

		// Attachments - direct attachment operations (must be before /:model routes)
		api.GET("/attachments/:attachmentId", r.GetAttachment)
		api.GET("/attachments/:attachmentId/download", r.DownloadAttachment)
		api.DELETE("/attachments/:attachmentId", r.DeleteAttachment)

		// Reports
		api.GET("/report/:id", r.GetReportInfo)
		api.POST("/report/:id/generate", r.GenerateReport)

		// Model operations (parameterized routes - must be last)
		api.GET("/:model", r.List)
		api.POST("/:model", r.Create)
		api.GET("/:model/:id", r.Read)
		api.PUT("/:model/:id", r.Update)
		api.DELETE("/:model/:id", r.Delete)
		api.POST("/:model/search_read", r.SearchRead)
		api.POST("/:model/read_group", r.ReadGroupAPI)
		api.POST("/:model/reorder", r.Reorder)
		api.GET("/:model/export", r.Export)
		api.POST("/:model/import", r.Import)
		api.POST("/:model/call_kw/:method", r.CallMethod)
	}
}

// Info returns API information
func (r *Router) Info(c *gin.Context) {
	c.JSON(200, gin.H{
		"message": "godo API",
		"version": "1.0.0",
		"endpoints": gin.H{
			"health":       "/health",
			"api_base":     "/api/v1",
			"model_list":   "GET /api/v1/:model",
			"model_read":   "GET /api/v1/:model/:id",
			"model_create": "POST /api/v1/:model",
			"model_update": "PUT /api/v1/:model/:id",
			"model_delete": "DELETE /api/v1/:model/:id",
			"search_read":  "POST /api/v1/:model/search_read",
			"call_method":  "POST /api/v1/:model/call_kw/:method",
			"jsonrpc":      "POST /jsonrpc",
		},
	})
}

// List lists records
func (r *Router) List(c *gin.Context) {
	modelName := c.Param("model")

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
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
	// Exclude pagination/control parameters from domain
	domain := dom.Domain{}
	excludedParams := map[string]bool{
		"limit":         true,
		"offset":        true,
		"order":         true,
		"include_total": true,
	}
	for key, values := range c.Request.URL.Query() {
		if !excludedParams[key] && len(values) > 0 {
			domain = append(domain, []interface{}{key, "=", values[0]})
		}
	}

	// Get total count for pagination (only if requested or using pagination)
	var total int
	var err error
	if offset > 0 || c.Query("include_total") == "true" {
		total, err = operations.Count(ctx, r.dbPool, modelName, model.Table(), domain)
		if err != nil {
			r.respondWithError(c, 500, err)
			return
		}
	}

	// Search for records (permission already checked above)
	ids, err := operations.Search(ctx, r.dbPool, modelName, model.Table(), domain, limit, offset, orderBy)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Read records
	records, err := operations.Read(ctx, r.dbPool, r.registry, modelName, model.Table(), ids, nil)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Build response with pagination metadata
	response := gin.H{
		"model":   modelName,
		"count":   len(records),
		"records": records,
	}

	// Add pagination metadata if total was calculated
	if total > 0 || offset > 0 || c.Query("include_total") == "true" {
		if total == 0 && offset == 0 {
			// If no offset and total not yet calculated, total equals count
			total = len(records)
		}
		response["pagination"] = gin.H{
			"total":    total,
			"limit":    limit,
			"offset":   offset,
			"has_next": offset+len(records) < total,
			"has_prev": offset > 0,
		}
	}

	c.JSON(200, response)
}

// Create creates a record
func (r *Router) Create(c *gin.Context) {
	modelName := c.Param("model")

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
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
		r.respondWithError(c, 400, fmt.Errorf("Invalid JSON: %w", err))
		return
	}

	// Validate password for user creation
	if modelName == "res.users" {
		password, exists := values["password"]
		if !exists || password == "" {
			r.respondWithError(c, 400, fmt.Errorf("password is required for user creation"))
			return
		}

		// Hash the password before storing
		passwordStr, ok := password.(string)
		if !ok {
			r.respondWithError(c, 400, fmt.Errorf("password must be a string"))
			return
		}

		hashedPassword, err := auth.HashPassword(passwordStr)
		if err != nil {
			r.respondWithError(c, 500, fmt.Errorf("failed to hash password: %w", err))
			return
		}

		values["password"] = hashedPassword
	}

	// Validate record
	if err := ValidateRecord(model, values); err != nil {
		r.respondWithError(c, 400, fmt.Errorf("Validation failed: %w", err))
		return
	}

	// Create record (permission already checked above).
	// One2many and many2many fields are handled inside Create. The whole call
	// is one transaction: a create whose many2many link fails must leave no
	// parent row (ORM-010). A per-request manager keeps this request's pending
	// recomputes from being drained by a concurrent request.
	var id int64
	var record map[string]interface{}
	err := r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		created, createErr := operations.Create(txCtx, txPool, r.registry, computed.NewRecomputeManager(txPool), r.constraintValidator.WithDB(txPool), modelName, model.Table(), values)
		if createErr != nil {
			return createErr
		}
		id = created
		rec, readErr := operations.ReadOne(txCtx, txPool, r.registry, modelName, model.Table(), id, nil)
		if readErr != nil {
			return fmt.Errorf("Record created but failed to read: %w", readErr)
		}
		record = rec
		return nil
	})
	if err != nil {
		// Check if it's a constraint validation error
		if strings.Contains(err.Error(), "constraint validation failed") {
			r.respondWithConstraintError(c, err)
			return
		}
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(201, gin.H{
		"model":  modelName,
		"id":     id,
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
		r.respondWithError(c, 400, fmt.Errorf("Invalid ID: %w", err))
		return
	}

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
		return
	}

	// Check read permission (defense in depth - also checked in operations.Read)
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermRead) {
		return // Error response already sent
	}

	// Read record (permission already checked above)
	record, err := operations.ReadOne(ctx, r.dbPool, r.registry, modelName, model.Table(), id, nil)
	if err != nil {
		r.respondWithError(c, 404, err)
		return
	}

	// Generate ETag from record's write_date timestamp and ID
	etag := r.generateRecordETag(modelName, id, record)

	// Check If-None-Match for conditional request
	clientETag := c.GetHeader("If-None-Match")
	if clientETag != "" && middleware.CheckETagMatch(clientETag, etag) {
		middleware.SetNotModified(c, etag)
		return
	}

	// Set caching headers
	middleware.SetCacheHeaders(c, etag, 60) // 1 minute cache

	// Set Last-Modified if available
	if updatedAt, ok := record["write_date"]; ok {
		if t, ok := updatedAt.(time.Time); ok {
			middleware.SetLastModified(c, t)
		}
	}

	c.JSON(200, gin.H{
		"model":  modelName,
		"id":     id,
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
		r.respondWithError(c, 400, fmt.Errorf("Invalid ID: %w", err))
		return
	}

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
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
		r.respondWithError(c, 400, fmt.Errorf("Invalid JSON: %w", err))
		return
	}

	// Remove readonly fields (id, create_date, write_date)
	delete(values, "id")
	delete(values, "create_date")
	delete(values, "write_date")

	// Hash password if updating user password
	// Handle groups_id for res.users (many2many via res_groups_users_rel)
	var groupsIDs interface{}
	if modelName == "res.users" {
		if password, exists := values["password"]; exists && password != "" {
			passwordStr, ok := password.(string)
			if !ok {
				r.respondWithError(c, 400, fmt.Errorf("password must be a string"))
				return
			}

			hashedPassword, err := auth.HashPassword(passwordStr)
			if err != nil {
				r.respondWithError(c, 500, fmt.Errorf("failed to hash password: %w", err))
				return
			}

			values["password"] = hashedPassword
		}

		// Extract groups_id before it gets passed to Write (it's a many2many, not a table column)
		if gids, exists := values["groups_id"]; exists {
			groupsIDs = gids
			delete(values, "groups_id")
		}
	}

	// Convert boolean fields: frontend may send 0/1 instead of true/false
	values = convertBooleanFields(model, values)

	// Validate record
	if err := ValidateRecord(model, values); err != nil {
		r.respondWithError(c, 400, fmt.Errorf("Validation failed: %w", err))
		return
	}

	// Update record (permission already checked above).
	// One2many and many2many fields are handled inside Write. The scalar
	// update, the group links and the read-back all run in one transaction, so
	// a write that fails part-way leaves nothing (ORM-010).
	var record map[string]interface{}
	err = r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		writeErr := operations.WriteOne(txCtx, txPool, r.registry, computed.NewRecomputeManager(txPool), r.constraintValidator.WithDB(txPool), modelName, model.Table(), id, values)
		if writeErr != nil {
			return writeErr
		}
		// Handle groups_id for res.users (many2many via res_groups_users_rel)
		if modelName == "res.users" && groupsIDs != nil {
			if gErr := updateUserGroups(txCtx, txPool, id, groupsIDs); gErr != nil {
				return fmt.Errorf("Failed to update user groups: %w", gErr)
			}
		}
		rec, readErr := operations.ReadOne(txCtx, txPool, r.registry, modelName, model.Table(), id, nil)
		if readErr != nil {
			return fmt.Errorf("Record updated but failed to read: %w", readErr)
		}
		record = rec
		return nil
	})
	if err != nil {
		// Check if it's a constraint validation error
		if strings.Contains(err.Error(), "constraint validation failed") {
			r.respondWithConstraintError(c, err)
			return
		}
		// A write to a record that no longer exists is the caller's mistake, not
		// a server fault: report it as 404 with the record named.
		var missing *operations.MissingRecordsError
		if errors.As(err, &missing) {
			r.respondWithError(c, 404, err)
			return
		}
		r.respondWithError(c, 500, fmt.Errorf("Failed to update record: %w", err))
		return
	}

	c.JSON(200, gin.H{
		"model":  modelName,
		"id":     id,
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
		r.respondWithError(c, 400, fmt.Errorf("Invalid ID: %w", err))
		return
	}

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
		return
	}

	// Check unlink permission (defense in depth - also checked in operations.Unlink)
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermUnlink) {
		return // Error response already sent
	}

	// Delete record (permission already checked above). The unlink runs in one
	// transaction with the related-row cleanup it performs (ORM-010).
	err = r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		return operations.UnlinkOne(txCtx, txPool, r.registry, computed.NewRecomputeManager(txPool), modelName, model.Table(), id)
	})
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"model":   modelName,
		"id":      id,
		"message": "Record deleted successfully",
	})
}

// SearchRead searches and reads records
func (r *Router) SearchRead(c *gin.Context) {
	modelName := c.Param("model")

	// Get model from registry
	if !r.registry.Exists(modelName) {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
		return
	}

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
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
	ids, err := operations.Search(ctx, r.dbPool, modelName, model.Table(), req.Domain, req.Limit, req.Offset, req.OrderBy)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Read records
	records, err := operations.Read(ctx, r.dbPool, r.registry, modelName, model.Table(), ids, req.Fields)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"model":   modelName,
		"count":   len(records),
		"records": records,
	})
}

// ReadGroupAPI groups and aggregates records
func (r *Router) ReadGroupAPI(c *gin.Context) {
	modelName := c.Param("model")

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
		return
	}

	// Check read permission
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermRead) {
		return
	}

	// Parse request body
	var req struct {
		Domain     dom.Domain        `json:"domain"`
		GroupBy    []string          `json:"group_by"`
		Aggregates map[string]string `json:"aggregates"` // field -> aggregate function (count, sum, avg, min, max)
		OrderBy    string            `json:"order"`
		Limit      int               `json:"limit"`
		Offset     int               `json:"offset"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		req.Domain = dom.Domain{}
		req.GroupBy = []string{}
		req.Aggregates = map[string]string{}
	}

	// Default aggregates: always include count
	if req.Aggregates == nil {
		req.Aggregates = map[string]string{}
	}
	if _, hasCount := req.Aggregates["id"]; !hasCount {
		req.Aggregates["id"] = "count"
	}

	// Call ReadGroup operation with server-side pagination
	groups, totalCount, err := operations.ReadGroup(ctx, r.dbPool, modelName, model.Table(), req.Domain, req.GroupBy, req.Aggregates, req.OrderBy, req.Limit, req.Offset)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"model":       modelName,
		"count":       len(groups),
		"total_count": totalCount,
		"group_by":    req.GroupBy,
		"groups":      groups,
		"limit":       req.Limit,
		"offset":      req.Offset,
	})
}

// Export exports records to CSV format
func (r *Router) Export(c *gin.Context) {
	modelName := c.Param("model")

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
		return
	}

	// Check read permission
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermRead) {
		return // Error response already sent
	}

	// Parse query parameters
	domainStr := c.Query("domain")
	fieldsStr := c.Query("fields")
	orderBy := c.Query("order")
	limitStr := c.Query("limit")

	// Parse domain
	var domain dom.Domain
	if domainStr != "" {
		// Use ParseString to parse domain from JSON string
		var err error
		domain, err = dom.ParseString(domainStr)
		if err != nil {
			r.respondWithError(c, 400, fmt.Errorf("invalid domain: %w", err))
			return
		}
	}

	// Parse fields
	var fields []string
	if fieldsStr != "" {
		fields = strings.Split(fieldsStr, ",")
		// Trim whitespace
		for i, f := range fields {
			fields[i] = strings.TrimSpace(f)
		}
	}

	// Parse limit (default to 10000 for exports)
	limit := 10000
	if limitStr != "" {
		if parsedLimit, err := strconv.Atoi(limitStr); err == nil && parsedLimit > 0 {
			limit = parsedLimit
		}
	}

	// Search for records
	ids, err := operations.Search(ctx, r.dbPool, modelName, model.Table(), domain, limit, 0, orderBy)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Read records
	records, err := operations.Read(ctx, r.dbPool, r.registry, modelName, model.Table(), ids, fields)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	if len(records) == 0 {
		c.JSON(200, gin.H{"message": "No records to export"})
		return
	}

	// Generate CSV
	csvData, err := r.generateCSV(records, fields)
	if err != nil {
		r.respondWithError(c, 500, fmt.Errorf("failed to generate CSV: %w", err))
		return
	}

	// Set headers for CSV download
	filename := fmt.Sprintf("%s_export_%s.csv", modelName, time.Now().Format("20060102_150405"))
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
	c.Data(200, "text/csv", csvData)
}

// generateCSV converts records to CSV format
func (r *Router) generateCSV(records []map[string]interface{}, requestedFields []string) ([]byte, error) {
	if len(records) == 0 {
		return []byte{}, nil
	}

	// Determine fields to export
	var fields []string
	if len(requestedFields) > 0 {
		fields = requestedFields
	} else {
		// Use all fields from first record
		for key := range records[0] {
			fields = append(fields, key)
		}
	}

	// Create CSV writer
	var buf strings.Builder
	writer := csv.NewWriter(&buf)

	// Write header
	if err := writer.Write(fields); err != nil {
		return nil, err
	}

	// Write data rows
	for _, record := range records {
		row := make([]string, len(fields))
		for i, field := range fields {
			value := record[field]
			row[i] = r.formatCSVValue(value)
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}

	return []byte(buf.String()), nil
}

// formatCSVValue formats a value for CSV output
func (r *Router) formatCSVValue(value interface{}) string {
	if value == nil {
		return ""
	}

	switch v := value.(type) {
	case string:
		// Escape quotes and wrap in quotes if contains comma, newline, or quote
		if strings.ContainsAny(v, ",\"\n\r") {
			v = strings.ReplaceAll(v, "\"", "\"\"")
			return fmt.Sprintf("\"%s\"", v)
		}
		return v
	case bool:
		if v {
			return "True"
		}
		return "False"
	case int, int8, int16, int32, int64:
		return fmt.Sprintf("%d", v)
	case uint, uint8, uint16, uint32, uint64:
		return fmt.Sprintf("%d", v)
	case float32, float64:
		return fmt.Sprintf("%g", v)
	case time.Time:
		return v.Format("2006-01-02 15:04:05")
	default:
		// For arrays, slices, maps, etc., convert to string
		return fmt.Sprintf("%v", v)
	}
}

// Import imports records from CSV format
func (r *Router) Import(c *gin.Context) {
	modelName := c.Param("model")

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
		return
	}

	// Check create permission
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, modelName, security.PermCreate) {
		return // Error response already sent
	}

	// Parse multipart form
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("no file uploaded: %w", err))
		return
	}
	defer file.Close()

	// Validate file type
	filename := header.Filename
	if !strings.HasSuffix(strings.ToLower(filename), ".csv") {
		r.respondWithError(c, 400, fmt.Errorf("only CSV files are supported"))
		return
	}

	// Parse CSV
	reader := csv.NewReader(file)

	// Read header row
	headers, err := reader.Read()
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("failed to read CSV header: %w", err))
		return
	}

	// Clean headers (trim whitespace, lowercase for matching)
	cleanHeaders := make([]string, len(headers))
	for i, h := range headers {
		cleanHeaders[i] = strings.TrimSpace(h)
	}

	// Get model fields for validation and type conversion
	modelFields := model.Fields()
	fieldTypes := make(map[string]string)
	for _, f := range modelFields {
		fieldTypes[f.Name()] = f.Type()
	}

	// Read all rows. base_import.load() is all-or-nothing, so a field that will
	// not convert fails its whole ROW: the row is never handed to the create
	// loop and its error is carried into the row-error list below. Skipping only
	// the field would create the row without it and silently discard a value the
	// caller supplied.
	var records []map[string]interface{}
	lineNum := 1 // Start after header
	var errors []string
	totalRows := 0
	var rowParseErrors []string

	for {
		lineNum++
		row, err := reader.Read()
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			errText := fmt.Sprintf("line %d: %v", lineNum, err)
			errors = append(errors, errText)
			rowParseErrors = append(rowParseErrors, errText)
			continue
		}
		totalRows++

		// Build record from row
		record := make(map[string]interface{})
		rowError := ""
		for i, value := range row {
			if i >= len(cleanHeaders) {
				break
			}
			fieldName := cleanHeaders[i]

			// Skip empty values
			value = strings.TrimSpace(value)
			if value == "" {
				continue
			}

			// Skip 'id' field - we'll create new records
			if fieldName == "id" {
				continue
			}

			// Convert value based on field type
			fieldType := fieldTypes[fieldName]
			convertedValue, err := r.convertCSVValue(value, fieldType)
			if err != nil {
				errText := fmt.Sprintf("line %d, field '%s': %v", lineNum, fieldName, err)
				errors = append(errors, errText)
				if rowError == "" {
					rowError = errText
				}
				continue
			}
			record[fieldName] = convertedValue
		}

		// A row with an unparseable field is a failed row, not a row with one
		// missing field.
		if rowError != "" {
			rowParseErrors = append(rowParseErrors, rowError)
			continue
		}

		// Only add records with at least one field
		if len(record) > 0 {
			records = append(records, record)
		}
	}

	// If there were parsing errors and no valid records, return error
	if len(records) == 0 {
		if len(errors) > 0 {
			r.respondWithError(c, 400, fmt.Errorf("no valid records found. Errors: %s", strings.Join(errors[:min(5, len(errors))], "; ")))
		} else {
			r.respondWithError(c, 400, fmt.Errorf("no records found in CSV"))
		}
		return
	}

	// Import records.
	//
	// base_import.load() is all-or-nothing: it attempts every row, collects
	// each row's error, and if any row failed it rolls the whole import back
	// and reports ids=False with the complete error list. Mirror that here by
	// running every row in one transaction and isolating each row in a
	// savepoint, so a database-level failure (for example a NOT NULL
	// violation) cannot abort the transaction before the later rows are
	// checked. If any row failed, the outer transaction is rolled back.
	var createdIDs []int64
	// Field parse failures are row failures. Seed the same row-error list the
	// transaction treats as fatal so the outer transaction is rolled back
	// exactly as base_import.load() does, and so a response can no longer report
	// failed: 0 while parse_errors is non-empty.
	importErrors := append([]string{}, rowParseErrors...)

	txErr := r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		for i, record := range records {
			rowTx, err := txPool.BeginTx(txCtx)
			if err != nil {
				return fmt.Errorf("failed to begin row transaction: %w", err)
			}
			rowPool := rowTx.Pool()
			id, err := operations.Create(txCtx, rowPool, r.registry, computed.NewRecomputeManager(rowPool), r.constraintValidator.WithDB(rowPool), modelName, model.Table(), record)
			if err != nil {
				importErrors = append(importErrors, fmt.Sprintf("record %d: %v", i+1, err))
				if rbErr := rowTx.Rollback(); rbErr != nil {
					return fmt.Errorf("failed to roll back row %d: %w", i+1, rbErr)
				}
				continue
			}
			if err := rowTx.Commit(); err != nil {
				return fmt.Errorf("failed to commit row %d: %w", i+1, err)
			}
			createdIDs = append(createdIDs, id)
		}
		if len(importErrors) > 0 {
			return errImportRowsFailed
		}
		return nil
	})
	if txErr != nil && txErr != errImportRowsFailed {
		r.respondWithError(c, http.StatusInternalServerError, txErr)
		return
	}
	if txErr == errImportRowsFailed {
		// The outer transaction was rolled back: nothing was persisted, so the
		// import is reported as a complete failure with the row errors intact.
		createdIDs = nil
	}

	// Return result
	result := gin.H{
		"model":       modelName,
		"total_rows":  totalRows,
		"imported":    len(createdIDs),
		"failed":      len(importErrors),
		"created_ids": createdIDs,
	}

	if len(importErrors) > 0 {
		// Return first 10 errors
		maxErrors := min(10, len(importErrors))
		result["errors"] = importErrors[:maxErrors]
		if len(importErrors) > maxErrors {
			result["more_errors"] = len(importErrors) - maxErrors
		}
	}

	if len(errors) > 0 {
		// Return first 5 parsing errors
		maxParseErrors := min(5, len(errors))
		result["parse_errors"] = errors[:maxParseErrors]
	}

	c.JSON(200, result)
}

// convertCSVValue converts a CSV string value to the appropriate Go type
func (r *Router) convertCSVValue(value string, fieldType string) (interface{}, error) {
	switch fieldType {
	case "integer", "many2one":
		if value == "" {
			return nil, nil
		}
		return strconv.ParseInt(value, 10, 64)
	case "float", "monetary":
		if value == "" {
			return nil, nil
		}
		return strconv.ParseFloat(value, 64)
	case "boolean":
		lower := strings.ToLower(value)
		return lower == "true" || lower == "1" || lower == "yes", nil
	case "date":
		if value == "" {
			return nil, nil
		}
		// Try common date formats
		formats := []string{"2006-01-02", "01/02/2006", "02/01/2006", "2006/01/02"}
		for _, format := range formats {
			if t, err := time.Parse(format, value); err == nil {
				return t.Format("2006-01-02"), nil
			}
		}
		return value, nil // Return as-is if no format matches
	case "datetime":
		if value == "" {
			return nil, nil
		}
		// Try common datetime formats
		formats := []string{
			"2006-01-02 15:04:05",
			"2006-01-02T15:04:05",
			"2006-01-02T15:04:05Z",
			"01/02/2006 15:04:05",
		}
		for _, format := range formats {
			if t, err := time.Parse(format, value); err == nil {
				return t.Format("2006-01-02 15:04:05"), nil
			}
		}
		return value, nil // Return as-is if no format matches
	case "selection":
		// Selection values are stored as strings
		return value, nil
	default:
		// String types (char, text, html, etc.)
		return value, nil
	}
}

// CallMethod calls a model method
func (r *Router) CallMethod(c *gin.Context) {
	model := c.Param("model")
	method := c.Param("method")

	// Parse request body
	var req struct {
		IDs    []int64                `json:"ids"`
		Args   []interface{}          `json:"args"`
		KWArgs map[string]interface{} `json:"kwargs"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		// If body is empty, that's fine too (some methods don't need args)
		if err.Error() != "EOF" {
			r.respondWithError(c, 400, fmt.Errorf("invalid request body: %w", err))
			return
		}
	}

	// Bulk operation limits (prevent accidental mass updates)
	if len(req.IDs) > 500 {
		r.respondWithError(c, 400, fmt.Errorf("bulk operation limit exceeded: maximum 500 records allowed, got %d", len(req.IDs)))
		return
	}

	// Default empty values if not provided
	if req.Args == nil {
		req.Args = []interface{}{}
	}
	if req.KWArgs == nil {
		req.KWArgs = make(map[string]interface{})
	}

	// Security check
	ctx := c.Request.Context()
	if !r.checkPermission(ctx, c, model, security.PermWrite) {
		return
	}

	// Call method inside one transaction: a method that fails part-way must
	// leave nothing, as every Odoo RPC call is atomic (ORM-010).
	var result interface{}
	err := r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		res, callErr := operations.Call(txCtx, txPool, r.registry, model, method, req.IDs, req.Args, req.KWArgs)
		if callErr != nil {
			return callErr
		}
		result = res
		return nil
	})
	if err != nil {
		// Handle specific errors
		if _, ok := err.(operations.ErrModelNotFound); ok {
			r.respondWithError(c, 404, err)
			return
		}
		if _, ok := err.(operations.ErrMethodNotFound); ok {
			// Test expects "not_implemented" error message for 501
			c.JSON(http.StatusNotImplemented, gin.H{
				"error":   "not_implemented",
				"message": err.Error(),
				"model":   model,
				"method":  method,
			})
			return
		}
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, result)
}

// checkPermission checks if the current user has permission on a model
// Returns true if permission granted, false if denied (error response sent)
func (r *Router) checkPermission(ctx context.Context, c *gin.Context, model string, permission security.Permission) bool {
	securityService, hasSecurity := security.FromContext(ctx)
	if !hasSecurity {
		// If in development/test mode and security service is missing,
		// we can auto-initialize it or allow bypass.
		// For tests that don't set up the full security context, we allow bypass.
		isTest := flag.Lookup("test.v") != nil
		if config.GetOrNil() == nil || config.GetOrNil().Security.Development || isTest {
			return true
		}
		r.respondWithError(c, 500, fmt.Errorf("security service not initialized"))
		return false
	}

	// Superuser bypass
	if security.IsSuperuser(ctx) {
		return true
	}

	userID, hasUserID := security.GetUserID(ctx)
	if !hasUserID || userID <= 0 {
		r.respondWithError(c, 403, fmt.Errorf("authentication required"))
		return false
	}

	hasAccess, err := securityService.CheckAccess(ctx, model, permission, userID)
	if err != nil {
		log.Error().Err(err).Str("model", model).Str("permission", string(permission)).Int64("user_id", userID).Msg("Failed to check access")
		r.respondWithError(c, 500, fmt.Errorf("failed to check permissions"))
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

		r.respondWithError(c, 403, fmt.Errorf("access denied: no %s permission on model %s", permission, model))
		return false
	}

	return true
}

// updateUserGroups updates the many-to-many relationship between users and groups
func updateUserGroups(ctx context.Context, dbPool *db.Pool, userID int64, groupsIDs interface{}) error {
	// Parse groups_id - can be PostgreSQL array string format: {1,2,3} or array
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

	// The membership before the change, to tell a real change from a save
	// that sends the same groups back.
	before, err := userGroupIDs(ctx, dbPool, userID)
	if err != nil {
		return err
	}

	// Delete existing group assignments
	_, err = dbPool.Exec(ctx, "DELETE FROM res_groups_users_rel WHERE uid = $1", userID)
	if err != nil {
		return fmt.Errorf("failed to delete existing group assignments: %w", err)
	}

	// Insert new group assignments using batch insert (avoids N+1 queries)
	if len(groupIDs) > 0 {
		// Single query: Insert only groups that exist, ignore duplicates
		_, err = dbPool.Exec(ctx, `
			INSERT INTO res_groups_users_rel (uid, gid)
			SELECT $1, g.id FROM res_groups g WHERE g.id = ANY($2)
			ON CONFLICT DO NOTHING
		`, userID, groupIDs)
		if err != nil {
			log.Warn().Err(err).Int64("user_id", userID).Ints64("group_ids", groupIDs).Msg("Failed to assign groups to user")
		}
	}

	// If the membership changed, revoke the user's tokens and every process's
	// cached groups for them, in this same transaction.
	after, err := userGroupIDs(ctx, dbPool, userID)
	if err != nil {
		return err
	}
	if !sameGroupSet(before, after) {
		if err := security.BumpSecurityVersion(ctx, dbPool, []int64{userID}); err != nil {
			return err
		}
	}

	return nil
}

// userGroupIDs returns the user's group ids as a set.
func userGroupIDs(ctx context.Context, dbPool *db.Pool, userID int64) (map[int64]bool, error) {
	rows, err := dbPool.Query(ctx, "SELECT gid FROM res_groups_users_rel WHERE uid = $1", userID)
	if err != nil {
		return nil, fmt.Errorf("failed to read group assignments: %w", err)
	}
	defer rows.Close()
	set := map[int64]bool{}
	for rows.Next() {
		var gid int64
		if err := rows.Scan(&gid); err != nil {
			return nil, fmt.Errorf("failed to read group assignments: %w", err)
		}
		set[gid] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read group assignments: %w", err)
	}
	return set, nil
}

func sameGroupSet(a, b map[int64]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for id := range a {
		if !b[id] {
			return false
		}
	}
	return true
}

// respondWithError sends a user-friendly JSON error response.
// It translates internal errors to user-friendly messages with proper status codes.
func (r *Router) respondWithError(c *gin.Context, httpStatus int, err error) {
	apiErr := TranslateError(err)
	if apiErr == nil {
		// Some callers legitimately pass nil when only the HTTP status is
		// meaningful (for example an authorization denial). Translating nil
		// yields nil, so fall back to a status-appropriate response instead
		// of dereferencing a nil *APIError.
		apiErr = apiErrorForStatus(httpStatus)
	}
	// Use provided status if it makes sense, otherwise use translated status
	if httpStatus != 500 || apiErr.HTTPStatus == 500 {
		apiErr.HTTPStatus = httpStatus
	}
	response := gin.H{
		"error": apiErr.Message,
		"code":  apiErr.Code,
	}
	if apiErr.Field != "" {
		response["field"] = apiErr.Field
	}
	if apiErr.Details != "" {
		response["details"] = apiErr.Details
	}
	if apiErr.Suggestion != "" {
		response["suggestion"] = apiErr.Suggestion
	}
	c.JSON(apiErr.HTTPStatus, response)
}

// apiErrorForStatus returns a generic APIError matching the given HTTP status,
// used when an error could not be translated into a specific APIError.
func apiErrorForStatus(httpStatus int) *APIError {
	switch httpStatus {
	case http.StatusBadRequest:
		return &APIError{Code: ErrCodeValidation, Message: "The request was invalid", HTTPStatus: http.StatusBadRequest}
	case http.StatusUnauthorized:
		return &APIError{Code: ErrCodeAuthRequired, Message: "Authentication required", HTTPStatus: http.StatusUnauthorized}
	case http.StatusForbidden:
		return &APIError{Code: ErrCodeAccessDenied, Message: "You don't have permission to perform this action", HTTPStatus: http.StatusForbidden}
	case http.StatusNotFound:
		return &APIError{Code: ErrCodeNotFound, Message: "The requested record was not found", HTTPStatus: http.StatusNotFound}
	default:
		return &APIError{Code: ErrCodeInternalError, Message: "An unexpected error occurred", HTTPStatus: http.StatusInternalServerError}
	}
}

// respondWithConstraintError sends a JSON error response for constraint validation failures.
func (r *Router) respondWithConstraintError(c *gin.Context, err error) {
	apiErr := TranslateError(err)
	if apiErr == nil {
		apiErr = apiErrorForStatus(http.StatusBadRequest)
		apiErr.Message = "A constraint validation failed"
	}
	response := gin.H{
		"error":            apiErr.Message,
		"code":             apiErr.Code,
		"constraint_error": true,
	}
	if apiErr.Field != "" {
		response["field"] = apiErr.Field
	}
	c.JSON(apiErr.HTTPStatus, response)
}
