package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"

	"github.com/rs/zerolog/log"
)

// ActionType defines the type of server action
type ActionType string

const (
	ActionTypeCode         ActionType = "code"
	ActionTypeObjectCreate ActionType = "object_create"
	ActionTypeObjectWrite  ActionType = "object_write"
	ActionTypeMulti        ActionType = "multi"
	ActionTypeEmail        ActionType = "email"
)

// ServerActionExecutor executes server actions
type ServerActionExecutor struct {
	dbPool   *db.Pool
	registry *registry.Registry
	handlers map[string]ActionHandler
	mu       sync.RWMutex
}

// ActionHandler is a function that handles a specific action code
type ActionHandler func(ctx context.Context, params map[string]interface{}) (interface{}, error)

// ActionContext provides context for action execution
type ActionContext struct {
	ActiveID       int64
	ActiveIDs      []int64
	ActiveModel    string
	UserID         int64
	OrganisationID int64
}

// coerceInt64 converts the numeric types returned by pgx (int32/int64) and by
// JSON decoding (float64) into an int64. Column reads of INTEGER columns yield
// int32; keeping the executor resilient avoids coupling execution semantics to
// the driver's scan representation.
func coerceInt64(v interface{}) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int32:
		return int64(n)
	case int16:
		return int64(n)
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case float32:
		return int64(n)
	}
	return 0
}

// NewServerActionExecutor creates a new executor
func NewServerActionExecutor(dbPool *db.Pool, reg *registry.Registry) *ServerActionExecutor {
	return &ServerActionExecutor{
		dbPool:   dbPool,
		registry: reg,
		handlers: make(map[string]ActionHandler),
	}
}

// RegisterHandler registers a handler for a specific action code
func (e *ServerActionExecutor) RegisterHandler(code string, handler ActionHandler) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.handlers[code] = handler
	log.Info().Str("code", code).Msg("Registered action handler")
}

// Execute executes a server action by ID
func (e *ServerActionExecutor) Execute(ctx context.Context, actionID int64, activeCtx *ActionContext) (interface{}, error) {
	// Read the action
	action, err := operations.ReadOne(ctx, e.dbPool, e.registry, "ir.actions.server", "ir_actions_server", actionID, nil)
	if err != nil {
		return nil, fmt.Errorf("action not found: %w", err)
	}

	return e.executeAction(ctx, action, activeCtx)
}

// executeAction executes a server action from its definition
func (e *ServerActionExecutor) executeAction(ctx context.Context, action map[string]interface{}, activeCtx *ActionContext) (interface{}, error) {
	actionType := ActionType("code")
	if t, ok := action["state"].(string); ok && t != "" {
		actionType = ActionType(t)
	}

	name, _ := action["name"].(string)
	log.Info().
		Str("name", name).
		Str("type", string(actionType)).
		Msg("Executing server action")

	switch actionType {
	case ActionTypeCode:
		return e.executeCodeAction(ctx, action, activeCtx)
	case ActionTypeObjectCreate:
		return e.executeObjectCreate(ctx, action, activeCtx)
	case ActionTypeObjectWrite:
		return e.executeObjectWrite(ctx, action, activeCtx)
	case ActionTypeMulti:
		return e.executeMultiAction(ctx, action, activeCtx)
	default:
		return nil, fmt.Errorf("unsupported action type: %s", actionType)
	}
}

// executeCodeAction executes a registered code handler
func (e *ServerActionExecutor) executeCodeAction(ctx context.Context, action map[string]interface{}, activeCtx *ActionContext) (interface{}, error) {
	code, ok := action["code"].(string)
	if !ok || code == "" {
		return nil, fmt.Errorf("no code defined for action")
	}

	e.mu.RLock()
	handler, exists := e.handlers[code]
	e.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("no handler registered for code: %s", code)
	}

	// Build params
	params := map[string]interface{}{
		"action": action,
	}
	if activeCtx != nil {
		params["active_id"] = activeCtx.ActiveID
		params["active_ids"] = activeCtx.ActiveIDs
		params["active_model"] = activeCtx.ActiveModel
		params["user_id"] = activeCtx.UserID
		params["company_id"] = activeCtx.OrganisationID
	}

	return handler(ctx, params)
}

// activeRecordIDs returns the record ids an action runner should act on. It
// mirrors the reference's object_write/object_create runners: active_ids when
// present, otherwise the singular active_id, otherwise none. An empty result
// means the action has no active record.
func activeRecordIDs(activeCtx *ActionContext) []int64 {
	if activeCtx == nil {
		return nil
	}
	if len(activeCtx.ActiveIDs) > 0 {
		return activeCtx.ActiveIDs
	}
	if activeCtx.ActiveID > 0 {
		return []int64{activeCtx.ActiveID}
	}
	return nil
}

// executeObjectCreate creates a new record
func (e *ServerActionExecutor) executeObjectCreate(ctx context.Context, action map[string]interface{}, activeCtx *ActionContext) (interface{}, error) {
	// The reference's object_create runner returns without creating anything
	// when the action has no active record; run() then answers False. Match that
	// no-op rather than creating a record the reference would not.
	if len(activeRecordIDs(activeCtx)) == 0 {
		return false, nil
	}

	// Get target model
	crudModelID := coerceInt64(action["crud_model_id"])
	if crudModelID <= 0 {
		return nil, fmt.Errorf("no crud_model_id defined")
	}

	// Look up model name
	modelRecord, err := operations.ReadOne(ctx, e.dbPool, e.registry, "ir.model", "ir_model", crudModelID, []string{"model"})
	if err != nil {
		return nil, fmt.Errorf("failed to get model: %w", err)
	}

	modelName, ok := modelRecord["model"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid model name")
	}

	// Get the model from registry
	model, ok := e.registry.Get(modelName)
	if !ok {
		return nil, fmt.Errorf("model %s not found in registry", modelName)
	}

	// Get values to create
	var values map[string]interface{}
	if valuesStr, ok := action["value"].(string); ok && valuesStr != "" {
		if err := json.Unmarshal([]byte(valuesStr), &values); err != nil {
			return nil, fmt.Errorf("failed to parse values: %w", err)
		}
	}

	if values == nil {
		values = make(map[string]interface{})
	}

	// Create the record
	id, err := operations.Create(ctx, e.dbPool, e.registry, nil, nil, modelName, model.Table(), values)
	if err != nil {
		return nil, fmt.Errorf("failed to create record: %w", err)
	}

	return map[string]interface{}{
		"id":    id,
		"model": modelName,
	}, nil
}

// executeObjectWrite updates records
func (e *ServerActionExecutor) executeObjectWrite(ctx context.Context, action map[string]interface{}, activeCtx *ActionContext) (interface{}, error) {
	activeIDs := activeRecordIDs(activeCtx)
	if len(activeIDs) == 0 {
		// The reference's object_write runner returns without writing when the
		// action has no active record; run() then answers False. Match that
		// no-op instead of raising "no active records to update".
		return false, nil
	}

	// Get target model (defaults to active model)
	modelName := activeCtx.ActiveModel
	if crudModelID := coerceInt64(action["crud_model_id"]); crudModelID > 0 {
		modelRecord, err := operations.ReadOne(ctx, e.dbPool, e.registry, "ir.model", "ir_model", crudModelID, []string{"model"})
		if err != nil {
			return nil, fmt.Errorf("failed to get model: %w", err)
		}
		if m, ok := modelRecord["model"].(string); ok {
			modelName = m
		}
	}

	model, ok := e.registry.Get(modelName)
	if !ok {
		return nil, fmt.Errorf("model %s not found in registry", modelName)
	}

	// Get values to write
	var values map[string]interface{}
	if valuesStr, ok := action["value"].(string); ok && valuesStr != "" {
		if err := json.Unmarshal([]byte(valuesStr), &values); err != nil {
			return nil, fmt.Errorf("failed to parse values: %w", err)
		}
	}

	if values == nil || len(values) == 0 {
		return nil, fmt.Errorf("no values to write")
	}

	// Update records
	for _, id := range activeIDs {
		if err := operations.WriteOne(ctx, e.dbPool, e.registry, nil, nil, modelName, model.Table(), id, values); err != nil {
			log.Warn().Err(err).Int64("id", id).Msg("Failed to update record")
		}
	}

	return map[string]interface{}{
		"updated": len(activeIDs),
		"model":   modelName,
	}, nil
}

// executeMultiAction executes multiple child actions
func (e *ServerActionExecutor) executeMultiAction(ctx context.Context, action map[string]interface{}, activeCtx *ActionContext) (interface{}, error) {
	// Get child actions
	childIDs, ok := action["child_ids"].([]interface{})
	if !ok {
		// Try to parse from string
		if idsStr, ok := action["child_ids"].(string); ok {
			if err := json.Unmarshal([]byte(idsStr), &childIDs); err != nil {
				return nil, fmt.Errorf("failed to parse child_ids: %w", err)
			}
		}
	}

	if len(childIDs) == 0 {
		return nil, fmt.Errorf("no child actions defined")
	}

	results := make([]interface{}, 0, len(childIDs))
	for _, childID := range childIDs {
		var id int64
		switch v := childID.(type) {
		case int64:
			id = v
		case float64:
			id = int64(v)
		case int:
			id = int64(v)
		default:
			continue
		}

		result, err := e.Execute(ctx, id, activeCtx)
		if err != nil {
			log.Warn().Err(err).Int64("child_id", id).Msg("Child action failed")
			results = append(results, map[string]interface{}{
				"id":    id,
				"error": err.Error(),
			})
		} else {
			results = append(results, map[string]interface{}{
				"id":     id,
				"result": result,
			})
		}
	}

	return map[string]interface{}{
		"children": results,
	}, nil
}

// Global executor instance
var globalExecutor *ServerActionExecutor

// InitServerActionExecutor initializes the global executor
func InitServerActionExecutor(dbPool *db.Pool, reg *registry.Registry) *ServerActionExecutor {
	globalExecutor = NewServerActionExecutor(dbPool, reg)
	return globalExecutor
}

// GetServerActionExecutor returns the global executor
func GetServerActionExecutor() *ServerActionExecutor {
	if globalExecutor == nil {
		panic("server action executor not initialized")
	}
	return globalExecutor
}

// GetServerActionExecutorOrNil returns the global executor or nil
func GetServerActionExecutorOrNil() *ServerActionExecutor {
	return globalExecutor
}
