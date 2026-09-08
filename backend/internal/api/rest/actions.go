package rest

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/buya-v/godo/internal/actions"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// ExecuteAction executes an action and returns the result
func (r *Router) ExecuteAction(c *gin.Context) {
	actionType := c.Param("type") // window, server, url
	actionIDStr := c.Param("id")

	actionID, err := parseID(actionIDStr)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid action ID: %w", err))
		return
	}

	ctx := c.Request.Context()

	switch actionType {
	case "window":
		r.executeWindowAction(ctx, c, actionID)
	case "server":
		r.executeServerAction(ctx, c, actionID)
	case "url":
		r.executeUrlAction(ctx, c, actionID)
	default:
		r.respondWithError(c, 400, fmt.Errorf("unknown action type: %s", actionType))
	}
}

// executeWindowAction executes a window action (opens a view)
func (r *Router) executeWindowAction(ctx context.Context, c *gin.Context, actionID int64) {
	// Window actions are technical metadata; reading one must still respect the
	// caller's model ACLs rather than bypassing the centralized enforcement
	// layer (see SEC-001). Without this a user could enumerate action records.
	if !r.checkPermission(ctx, c, "ir.actions.act_window", security.PermRead) {
		return
	}

	// Read the action
	action, err := operations.ReadOne(ctx, r.dbPool, r.registry, "ir.actions.act_window", "ir_actions_act_window", actionID, nil)
	if err != nil {
		r.respondWithError(c, 404, fmt.Errorf("action not found: %w", err))
		return
	}

	// Extract action data
	resModel, ok := action["res_model"].(string)
	if !ok {
		r.respondWithError(c, 400, fmt.Errorf("invalid res_model in action"))
		return
	}

	viewMode := "tree,form"
	if v, ok := action["view_mode"].(string); ok && v != "" {
		viewMode = v
	}

	var domain interface{}
	if d, ok := action["domain"].(string); ok && d != "" {
		if err := json.Unmarshal([]byte(d), &domain); err != nil {
			log.Warn().Err(err).Msg("Failed to parse action domain")
		}
	}

	var contextData map[string]interface{}
	if ctxStr, ok := action["context"].(string); ok && ctxStr != "" {
		if err := json.Unmarshal([]byte(ctxStr), &contextData); err != nil {
			log.Warn().Err(err).Msg("Failed to parse action context")
		}
	}

	limit := 80
	if l, ok := action["limit"].(int64); ok {
		limit = int(l)
	}

	// Return action result
	c.JSON(200, gin.H{
		"type":      "window",
		"action_id": actionID,
		"res_model": resModel,
		"view_mode": viewMode,
		"domain":    domain,
		"context":   contextData,
		"limit":     limit,
		"target":    action["target"],
		"view_id":   action["view_id"],
	})
}

// executeServerAction executes a server action
func (r *Router) executeServerAction(ctx context.Context, c *gin.Context, actionID int64) {
	// Server actions can trigger writes to business models. Reading the action
	// definition must be ACL-gated like any other technical record (see SEC-001);
	// the executor still enforces target-model ACLs on the mutations it performs.
	if !r.checkPermission(ctx, c, "ir.actions.server", security.PermRead) {
		return
	}

	executor := actions.GetServerActionExecutorOrNil()
	if executor == nil {
		// Fall back to basic response
		action, err := operations.ReadOne(ctx, r.dbPool, r.registry, "ir.actions.server", "ir_actions_server", actionID, nil)
		if err != nil {
			r.respondWithError(c, 404, fmt.Errorf("action not found: %w", err))
			return
		}
		c.JSON(200, gin.H{
			"type":      "server",
			"action_id": actionID,
			"name":      action["name"],
			"message":   "Server action executor not initialized",
		})
		return
	}

	// Build action context from request
	actionCtx := &actions.ActionContext{}

	// Get user ID from context
	if userID, ok := security.GetUserID(ctx); ok {
		actionCtx.UserID = userID
	}

	// Get active_id and active_ids from query params or request body
	if activeID := c.Query("active_id"); activeID != "" {
		if id, err := strconv.ParseInt(activeID, 10, 64); err == nil {
			actionCtx.ActiveID = id
			actionCtx.ActiveIDs = []int64{id}
		}
	}
	if activeModel := c.Query("active_model"); activeModel != "" {
		actionCtx.ActiveModel = activeModel
	}

	// Execute the action
	result, err := executor.Execute(ctx, actionID, actionCtx)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"type":      "server",
		"action_id": actionID,
		"result":    result,
	})
}

// executeUrlAction executes a URL action (returns URL to open)
func (r *Router) executeUrlAction(ctx context.Context, c *gin.Context, actionID int64) {
	// URL action metadata may contain internal endpoints; gate it behind the
	// caller's read ACL on the technical model (see SEC-001).
	if !r.checkPermission(ctx, c, "ir.actions.url", security.PermRead) {
		return
	}

	// Read the action
	action, err := operations.ReadOne(ctx, r.dbPool, r.registry, "ir.actions.url", "ir_actions_url", actionID, nil)
	if err != nil {
		r.respondWithError(c, 404, fmt.Errorf("action not found: %w", err))
		return
	}

	url, ok := action["url"].(string)
	if !ok {
		r.respondWithError(c, 400, fmt.Errorf("invalid url in action"))
		return
	}

	target := "new"
	if t, ok := action["target"].(string); ok && t != "" {
		target = t
	}

	c.JSON(200, gin.H{
		"type":      "url",
		"action_id": actionID,
		"url":       url,
		"target":    target,
	})
}

// parseID parses a string ID to int64
func parseID(idStr string) (int64, error) {
	var id int64
	_, err := fmt.Sscanf(idStr, "%d", &id)
	return id, err
}
