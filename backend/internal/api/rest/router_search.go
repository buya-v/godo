package rest

import (
	"context"
	"flag"
	"net/http"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/config"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// GlobalSearchResult represents a search result from a model
type GlobalSearchResult struct {
	Model      string                   `json:"model"`
	ModelName  string                   `json:"model_name"`
	Records    []map[string]interface{} `json:"records"`
	TotalCount int                      `json:"total_count"`
	HasMore    bool                     `json:"has_more"`
}

// GlobalSearchResponse is the response for global search
type GlobalSearchResponse struct {
	Query   string               `json:"query"`
	Results []GlobalSearchResult `json:"results"`
	Total   int                  `json:"total"`
}

// searchableModels defines which models can be searched globally
// and their searchable fields
var searchableModels = map[string][]string{
	"res.partner":     {"name", "email", "phone", "city"},
	"res.users":       {"login", "email", "name"},
	"product.product": {"name", "default_code", "description"},
	"ir.ui.menu":      {"name"},
}

// SetupSearchRoutes sets up global search routes
func (r *Router) SetupSearchRoutes() {
	api := r.engine.Group("/api/v1")
	{
		api.GET("/search", r.GlobalSearch)
		api.GET("/search/models", r.SearchableModels)
	}
}

// GlobalSearch performs search across multiple models
func (r *Router) GlobalSearch(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Search query 'q' is required",
		})
		return
	}

	// Optional: limit which models to search
	modelsParam := c.Query("models")
	var modelsToSearch []string
	if modelsParam != "" {
		modelsToSearch = strings.Split(modelsParam, ",")
	} else {
		// Search all searchable models
		for model := range searchableModels {
			modelsToSearch = append(modelsToSearch, model)
		}
	}

	// Limit per model (default 5)
	limitPerModel := 5
	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 20 {
			limitPerModel = l
		}
	}

	ctx := c.Request.Context()
	var results []GlobalSearchResult
	totalResults := 0

	for _, modelName := range modelsToSearch {
		fields, ok := searchableModels[modelName]
		if !ok {
			continue
		}

		// Check if model exists in registry
		model, exists := r.registry.Get(modelName)
		if !exists {
			continue
		}

		// Check if user has read permission on this model
		if !r.hasPermissionSilent(ctx, modelName, security.PermRead) {
			continue
		}

		// Build OR domain for searchable fields
		// domain = ["|", "|", ["field1", "ilike", query], ["field2", "ilike", query], ...]
		var domainParts []interface{}
		for i := 0; i < len(fields)-1; i++ {
			domainParts = append(domainParts, "|")
		}
		for _, field := range fields {
			domainParts = append(domainParts, []interface{}{field, "ilike", "%" + query + "%"})
		}

		domain := dom.Domain(make([]interface{}, len(domainParts)))
		for i, part := range domainParts {
			domain[i] = part
		}

		// Perform search
		ids, err := operations.Search(ctx, r.dbPool, modelName, model.Table(), domain, limitPerModel+1, 0, "id desc")
		if err != nil {
			log.Warn().Err(err).Str("model", modelName).Msg("Global search failed for model")
			continue
		}

		if len(ids) == 0 {
			continue
		}

		hasMore := len(ids) > limitPerModel
		searchIDs := ids
		if hasMore {
			searchIDs = ids[:limitPerModel]
		}

		// Read records
		records, err := operations.Read(ctx, r.dbPool, r.registry, modelName, model.Table(), searchIDs, getDisplayFields(modelName))
		if err != nil {
			log.Warn().Err(err).Str("model", modelName).Msg("Global search read failed for model")
			continue
		}

		// Get total count for this model
		totalCount, _ := operations.Count(ctx, r.dbPool, modelName, model.Table(), domain)

		result := GlobalSearchResult{
			Model:      modelName,
			ModelName:  model.Description(),
			Records:    records,
			TotalCount: totalCount,
			HasMore:    hasMore,
		}

		results = append(results, result)
		totalResults += len(records)
	}

	c.JSON(http.StatusOK, GlobalSearchResponse{
		Query:   query,
		Results: results,
		Total:   totalResults,
	})
}

// SearchableModels returns list of models that can be searched
func (r *Router) SearchableModels(c *gin.Context) {
	ctx := c.Request.Context()

	var models []gin.H
	for modelName, fields := range searchableModels {
		// Check if model exists
		model, exists := r.registry.Get(modelName)
		if !exists {
			continue
		}

		// Check if user has read permission
		if !r.hasPermissionSilent(ctx, modelName, security.PermRead) {
			continue
		}

		models = append(models, gin.H{
			"model":  modelName,
			"name":   model.Description(),
			"fields": fields,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"models": models,
	})
}

// getDisplayFields returns the fields to display in search results for a model
func getDisplayFields(modelName string) []string {
	switch modelName {
	case "res.partner":
		return []string{"id", "name", "email", "phone", "city", "is_company"}
	case "res.users":
		return []string{"id", "login", "email", "name", "active"}
	case "product.product":
		return []string{"id", "name", "default_code", "list_price", "active"}
	case "ir.ui.menu":
		return []string{"id", "name", "parent_id", "sequence"}
	default:
		return []string{"id", "name"}
	}
}

// hasPermissionSilent checks permission without sending error response
// Used for global search where we silently skip models user can't access
func (r *Router) hasPermissionSilent(ctx context.Context, model string, permission security.Permission) bool {
	securityService, hasSecurity := security.FromContext(ctx)
	if !hasSecurity {
		// No security service - allow in development mode or if no config loaded (tests)
		isTest := flag.Lookup("test.v") != nil
		return config.GetOrNil() == nil || config.GetOrNil().Security.Development || isTest
	}

	// Superuser bypass
	if security.IsSuperuser(ctx) {
		return true
	}

	userID, hasUserID := security.GetUserID(ctx)
	if !hasUserID || userID <= 0 {
		return false
	}

	hasAccess, err := securityService.CheckAccess(ctx, model, permission, userID)
	if err != nil {
		log.Debug().Err(err).Str("model", model).Msg("Permission check failed")
		return false
	}
	return hasAccess
}
