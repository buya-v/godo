package rest

import (
	"context"
	"encoding/json"
	"fmt"

	"godo/internal/orm/operations"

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
		"type":       "window",
		"action_id":  actionID,
		"res_model":  resModel,
		"view_mode":  viewMode,
		"domain":     domain,
		"context":    contextData,
		"limit":      limit,
		"target":     action["target"],
		"view_id":    action["view_id"],
	})
}

// executeServerAction executes a server action
func (r *Router) executeServerAction(ctx context.Context, c *gin.Context, actionID int64) {
	// Read the action
	action, err := operations.ReadOne(ctx, r.dbPool, r.registry, "ir.actions.server", "ir_actions_server", actionID, nil)
	if err != nil {
		r.respondWithError(c, 404, fmt.Errorf("action not found: %w", err))
		return
	}

	// For now, server actions are not implemented (would need code execution)
	// Return action info for now
	c.JSON(200, gin.H{
		"type":      "server",
		"action_id": actionID,
		"name":      action["name"],
		"message":   "Server actions not yet implemented",
	})
}

// executeUrlAction executes a URL action (returns URL to open)
func (r *Router) executeUrlAction(ctx context.Context, c *gin.Context, actionID int64) {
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

