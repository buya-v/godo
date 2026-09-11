package rest

import (
	"context"
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/workflow"
)

// SetupWorkflowRoutes registers workflow-related API endpoints
func (r *Router) SetupWorkflowRoutes() {
	api := r.engine.Group("/api/v1")
	{
		// Workflow routes - use /workflow prefix to avoid conflicts with model routes
		api.GET("/workflow/:model", r.GetWorkflow)
		api.POST("/workflow/:model/:id/transitions", r.GetAvailableTransitions)
		api.POST("/workflow/:model/:id/execute", r.ExecuteTransition)
		api.GET("/workflow/:model/:id/history", r.GetWorkflowHistory)
	}
}

// GetWorkflow returns the workflow definition for a model
func (r *Router) GetWorkflow(c *gin.Context) {
	modelName := c.Param("model")
	ctx := c.Request.Context()

	// Check if model exists
	if _, ok := r.registry.Get(modelName); !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
		return
	}

	// Check read permission
	if !r.checkPermission(ctx, c, modelName, security.PermRead) {
		return
	}

	// Get workflow engine
	engine := workflow.NewEngineWithRegistry(r.dbPool, r.registry)

	// Get workflow for model
	wf, err := engine.GetWorkflow(ctx, modelName)
	if err != nil {
		// No workflow defined is not an error, return empty
		c.JSON(200, gin.H{
			"model":    modelName,
			"workflow": nil,
			"message":  "No workflow defined for this model",
		})
		return
	}

	c.JSON(200, gin.H{
		"model":    modelName,
		"workflow": wf,
	})
}

// GetAvailableTransitions returns transitions available from the record's current state
func (r *Router) GetAvailableTransitions(c *gin.Context) {
	modelName := c.Param("model")
	idStr := c.Param("id")
	ctx := c.Request.Context()

	recordID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid record ID"))
		return
	}

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
		return
	}

	// Check read permission
	if !r.checkPermission(ctx, c, modelName, security.PermRead) {
		return
	}

	// Get workflow engine
	engine := workflow.NewEngineWithRegistry(r.dbPool, r.registry)

	// Get workflow for model
	wf, err := engine.GetWorkflow(ctx, modelName)
	if err != nil {
		c.JSON(200, gin.H{
			"model":       modelName,
			"record_id":   recordID,
			"transitions": []interface{}{},
			"message":     "No workflow defined for this model",
		})
		return
	}

	// Read the record to get current state
	record, err := operations.ReadOne(ctx, r.dbPool, r.registry, modelName, model.Table(), recordID, nil)
	if err != nil {
		r.respondWithError(c, 404, fmt.Errorf("record not found: %w", err))
		return
	}

	// Get current state from record
	currentState := ""
	if stateVal, ok := record[wf.StateField]; ok {
		currentState = fmt.Sprintf("%v", stateVal)
	}

	// Get available transitions
	transitions, err := engine.GetAvailableTransitions(ctx, wf, currentState, record)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"model":         modelName,
		"record_id":     recordID,
		"current_state": currentState,
		"transitions":   transitions,
	})
}

// ExecuteTransition executes a workflow transition
func (r *Router) ExecuteTransition(c *gin.Context) {
	modelName := c.Param("model")
	idStr := c.Param("id")
	ctx := c.Request.Context()

	recordID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid record ID"))
		return
	}

	// Parse request body
	var req struct {
		ToState string `json:"to_state" binding:"required"`
		Reason  string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		r.respondWithError(c, 400, fmt.Errorf("to_state is required"))
		return
	}

	// Get model from registry
	model, ok := r.registry.Get(modelName)
	if !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
		return
	}

	// Check write permission
	if !r.checkPermission(ctx, c, modelName, security.PermWrite) {
		return
	}

	// Get workflow engine
	engine := workflow.NewEngineWithRegistry(r.dbPool, r.registry)

	// Get workflow for model
	wf, err := engine.GetWorkflow(ctx, modelName)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("no workflow defined for model %s", modelName))
		return
	}

	// Read the record to get current state
	record, err := operations.ReadOne(ctx, r.dbPool, r.registry, modelName, model.Table(), recordID, nil)
	if err != nil {
		r.respondWithError(c, 404, fmt.Errorf("record not found: %w", err))
		return
	}

	// Get current state from record
	currentState := ""
	if stateVal, ok := record[wf.StateField]; ok {
		currentState = fmt.Sprintf("%v", stateVal)
	}

	// Validate that transition is available
	available, err := engine.GetAvailableTransitions(ctx, wf, currentState, record)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	transitionAllowed := false
	for _, t := range available {
		if t.ToState == req.ToState {
			transitionAllowed = true
			break
		}
	}

	if !transitionAllowed {
		r.respondWithError(c, 400, fmt.Errorf("transition to %s is not allowed from current state %s", req.ToState, currentState))
		return
	}

	// Execute the transition. The state write, the transition effect and the
	// history row are applied atomically inside the engine; wrapping the call
	// in a transaction also joins the request environment and the ORM side
	// effects to it (ORM-010), so an effect failure leaves no partial
	// transition behind.
	err = r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		engine := workflow.NewEngineWithRegistry(txPool, r.registry)
		return engine.ExecuteTransition(txCtx, wf, recordID, currentState, req.ToState, req.Reason)
	})
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"success":    true,
		"model":      modelName,
		"record_id":  recordID,
		"from_state": currentState,
		"to_state":   req.ToState,
		"message":    fmt.Sprintf("Transition from %s to %s completed", currentState, req.ToState),
	})
}

// GetWorkflowHistory returns the transition history for a record
func (r *Router) GetWorkflowHistory(c *gin.Context) {
	modelName := c.Param("model")
	idStr := c.Param("id")
	ctx := c.Request.Context()

	recordID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid record ID"))
		return
	}

	// Check if model exists
	if _, ok := r.registry.Get(modelName); !ok {
		r.respondWithError(c, 404, fmt.Errorf("model %s not found", modelName))
		return
	}

	// Check read permission
	if !r.checkPermission(ctx, c, modelName, security.PermRead) {
		return
	}

	// Get workflow engine
	engine := workflow.NewEngineWithRegistry(r.dbPool, r.registry)

	// Get history
	history, err := engine.GetHistory(ctx, modelName, recordID)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"model":     modelName,
		"record_id": recordID,
		"history":   history,
		"count":     len(history),
	})
}
