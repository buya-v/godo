package workflow

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/security"

	"github.com/rs/zerolog/log"
)

// State represents a workflow state
type State struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`        // Value stored in records
	Label       string `json:"label"`       // Display label
	Sequence    int    `json:"sequence"`
	Description string `json:"description"`
	Fold        bool   `json:"fold"`
	IsStart     bool   `json:"is_start"`
	IsTerminal  bool   `json:"is_terminal"`
}

// Transition represents a state transition
type Transition struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"` // Button label
	FromStateID int64      `json:"from_state_id"`
	FromState   string     `json:"from_state"`
	ToStateID   int64      `json:"to_state_id"`
	ToState     string     `json:"to_state"`
	Condition   dom.Domain `json:"condition"` // Domain-based guard condition
	ActionType  string     `json:"action_type"`
	ActionData  string     `json:"action_data"`
	GroupIDs    []int64    `json:"group_ids"`
	Sequence    int        `json:"sequence"`
	Active      bool       `json:"active"`
}

// Workflow represents a workflow definition
type Workflow struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Model       string       `json:"model"`
	StateField  string       `json:"state_field"`
	Active      bool         `json:"active"`
	States      []State      `json:"states"`
	Transitions []Transition `json:"transitions"`
}

// HistoryEntry represents a workflow history record
type HistoryEntry struct {
	ID           int64  `json:"id"`
	WorkflowID   int64  `json:"workflow_id"`
	Model        string `json:"model"`
	RecordID     int64  `json:"record_id"`
	FromState    string `json:"from_state"`
	ToState      string `json:"to_state"`
	TransitionID int64  `json:"transition_id,omitempty"`
	UserID       int64  `json:"user_id,omitempty"`
	Reason       string `json:"reason,omitempty"`
	CreatedAt    string `json:"created_at"`
}

// Engine executes workflow transitions
type Engine struct {
	dbPool *db.Pool
}

// NewEngine creates a new workflow engine
func NewEngine(dbPool *db.Pool) *Engine {
	return &Engine{dbPool: dbPool}
}

// GetWorkflow retrieves a workflow definition by model name
func (e *Engine) GetWorkflow(ctx context.Context, model string) (*Workflow, error) {
	// Query workflow
	row := e.dbPool.QueryRow(ctx, `
		SELECT id, name, model, state_field, active
		FROM ir_workflow
		WHERE model = $1 AND active = TRUE
		LIMIT 1
	`, model)

	var wf Workflow
	var stateField *string
	err := row.Scan(&wf.ID, &wf.Name, &wf.Model, &stateField, &wf.Active)
	if err != nil {
		return nil, fmt.Errorf("workflow not found for model %s: %w", model, err)
	}
	if stateField != nil {
		wf.StateField = *stateField
	} else {
		wf.StateField = "state"
	}

	// Load states
	rows, err := e.dbPool.Query(ctx, `
		SELECT id, name, label, sequence, COALESCE(description, ''), fold, is_start, is_terminal
		FROM ir_workflow_state
		WHERE workflow_id = $1
		ORDER BY sequence, id
	`, wf.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to load states: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var s State
		if err := rows.Scan(&s.ID, &s.Name, &s.Label, &s.Sequence, &s.Description, &s.Fold, &s.IsStart, &s.IsTerminal); err != nil {
			return nil, fmt.Errorf("failed to scan state: %w", err)
		}
		wf.States = append(wf.States, s)
	}

	// Load transitions
	rows, err = e.dbPool.Query(ctx, `
		SELECT t.id, t.name, t.from_state_id, fs.name, t.to_state_id, ts.name,
		       COALESCE(t.condition, ''), COALESCE(t.action_type, ''), COALESCE(t.action_data, ''),
		       t.sequence, t.active
		FROM ir_workflow_transition t
		JOIN ir_workflow_state fs ON t.from_state_id = fs.id
		JOIN ir_workflow_state ts ON t.to_state_id = ts.id
		WHERE t.workflow_id = $1 AND t.active = TRUE
		ORDER BY t.sequence, t.id
	`, wf.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to load transitions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var t Transition
		var condition string
		if err := rows.Scan(&t.ID, &t.Name, &t.FromStateID, &t.FromState, &t.ToStateID, &t.ToState,
			&condition, &t.ActionType, &t.ActionData, &t.Sequence, &t.Active); err != nil {
			return nil, fmt.Errorf("failed to scan transition: %w", err)
		}

		// Parse condition if present
		if condition != "" && condition != "[]" {
			if err := json.Unmarshal([]byte(condition), &t.Condition); err != nil {
				log.Warn().Err(err).Int64("transition_id", t.ID).Msg("Failed to parse transition condition")
			}
		}

		// Load allowed group IDs
		groupRows, err := e.dbPool.Query(ctx, `
			SELECT group_id FROM ir_workflow_transition_group_rel WHERE transition_id = $1
		`, t.ID)
		if err == nil {
			for groupRows.Next() {
				var gid int64
				if groupRows.Scan(&gid) == nil {
					t.GroupIDs = append(t.GroupIDs, gid)
				}
			}
			groupRows.Close()
		}

		wf.Transitions = append(wf.Transitions, t)
	}

	return &wf, nil
}

// GetAvailableTransitions returns transitions available from the current state
// It checks conditions and user permissions
func (e *Engine) GetAvailableTransitions(ctx context.Context, workflow *Workflow, currentState string, record map[string]interface{}) ([]Transition, error) {
	var available []Transition

	userID, _ := security.GetUserID(ctx)
	userGroups, _ := e.getUserGroups(ctx, userID)

	for _, t := range workflow.Transitions {
		if t.FromState != currentState {
			continue
		}

		// Check group permission
		if len(t.GroupIDs) > 0 {
			if !hasCommonGroup(t.GroupIDs, userGroups) {
				continue
			}
		}

		// Check domain condition
		if len(t.Condition) > 0 {
			matches, err := e.evaluateCondition(ctx, t.Condition, record)
			if err != nil {
				log.Warn().Err(err).Int64("transition_id", t.ID).Msg("Failed to evaluate condition")
				continue
			}
			if !matches {
				continue
			}
		}

		available = append(available, t)
	}

	return available, nil
}

// ExecuteTransition executes a state transition
func (e *Engine) ExecuteTransition(ctx context.Context, workflow *Workflow, recordID int64, fromState, toState string, reason string) error {
	// Find transition
	var transition *Transition
	for _, t := range workflow.Transitions {
		if t.FromState == fromState && t.ToState == toState {
			transition = &t
			break
		}
	}

	if transition == nil {
		return fmt.Errorf("no transition from %s to %s", fromState, toState)
	}

	// Validate the source state is not terminal
	for _, s := range workflow.States {
		if s.Name == fromState && s.IsTerminal {
			return fmt.Errorf("cannot transition from terminal state %s", fromState)
		}
	}

	// Check user permission
	userID, _ := security.GetUserID(ctx)
	if len(transition.GroupIDs) > 0 {
		userGroups, _ := e.getUserGroups(ctx, userID)
		if !hasCommonGroup(transition.GroupIDs, userGroups) {
			return fmt.Errorf("user not authorized for transition %s", transition.Name)
		}
	}

	// Execute action if configured
	if transition.ActionType != "" {
		if err := e.executeAction(ctx, transition, workflow.Model, recordID); err != nil {
			log.Error().Err(err).
				Int64("transition_id", transition.ID).
				Str("action_type", transition.ActionType).
				Msg("Failed to execute transition action")
			// Don't block transition on action failure, just log it
		}
	}

	// Record history
	if err := e.recordHistory(ctx, workflow, recordID, fromState, toState, transition.ID, userID, reason); err != nil {
		log.Warn().Err(err).Msg("Failed to record workflow history")
	}

	log.Info().
		Str("model", workflow.Model).
		Int64("record_id", recordID).
		Str("from", fromState).
		Str("to", toState).
		Int64("user_id", userID).
		Msg("Workflow transition executed")

	return nil
}

// GetHistory retrieves transition history for a record
func (e *Engine) GetHistory(ctx context.Context, model string, recordID int64) ([]HistoryEntry, error) {
	rows, err := e.dbPool.Query(ctx, `
		SELECT h.id, h.workflow_id, h.model, h.record_id,
		       COALESCE(h.from_state, ''), h.to_state,
		       COALESCE(h.transition_id, 0), COALESCE(h.user_id, 0),
		       COALESCE(h.reason, ''), h.created_at::text
		FROM ir_workflow_history h
		WHERE h.model = $1 AND h.record_id = $2
		ORDER BY h.created_at DESC
	`, model, recordID)
	if err != nil {
		return nil, fmt.Errorf("failed to query history: %w", err)
	}
	defer rows.Close()

	var history []HistoryEntry
	for rows.Next() {
		var h HistoryEntry
		if err := rows.Scan(&h.ID, &h.WorkflowID, &h.Model, &h.RecordID,
			&h.FromState, &h.ToState, &h.TransitionID, &h.UserID,
			&h.Reason, &h.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan history: %w", err)
		}
		history = append(history, h)
	}

	return history, nil
}

// recordHistory saves a transition to the history table
func (e *Engine) recordHistory(ctx context.Context, workflow *Workflow, recordID int64, fromState, toState string, transitionID, userID int64, reason string) error {
	if e.dbPool == nil {
		// Skip history recording if no database pool (testing)
		return nil
	}
	_, err := e.dbPool.Exec(ctx, `
		INSERT INTO ir_workflow_history (workflow_id, model, record_id, from_state, to_state, transition_id, user_id, reason)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, 0), NULLIF($7, 0), NULLIF($8, ''))
	`, workflow.ID, workflow.Model, recordID, fromState, toState, transitionID, userID, reason)
	return err
}

// evaluateCondition evaluates a domain condition against a record
func (e *Engine) evaluateCondition(ctx context.Context, condition dom.Domain, record map[string]interface{}) (bool, error) {
	if len(condition) == 0 {
		return true, nil
	}

	// Evaluate each condition tuple
	for _, item := range condition {
		tuple, ok := item.([]interface{})
		if !ok || len(tuple) < 3 {
			continue
		}

		fieldName, _ := tuple[0].(string)
		operator, _ := tuple[1].(string)
		value := tuple[2]

		recordValue, exists := record[fieldName]
		if !exists {
			return false, nil
		}

		if !compareValues(recordValue, operator, value) {
			return false, nil
		}
	}

	return true, nil
}

// compareValues compares two values using the given operator
func compareValues(recordValue interface{}, operator string, conditionValue interface{}) bool {
	switch operator {
	case "=":
		return fmt.Sprintf("%v", recordValue) == fmt.Sprintf("%v", conditionValue)
	case "!=":
		return fmt.Sprintf("%v", recordValue) != fmt.Sprintf("%v", conditionValue)
	case ">":
		return toFloat(recordValue) > toFloat(conditionValue)
	case ">=":
		return toFloat(recordValue) >= toFloat(conditionValue)
	case "<":
		return toFloat(recordValue) < toFloat(conditionValue)
	case "<=":
		return toFloat(recordValue) <= toFloat(conditionValue)
	case "in":
		if list, ok := conditionValue.([]interface{}); ok {
			for _, v := range list {
				if fmt.Sprintf("%v", recordValue) == fmt.Sprintf("%v", v) {
					return true
				}
			}
			return false
		}
		return false
	case "not in":
		if list, ok := conditionValue.([]interface{}); ok {
			for _, v := range list {
				if fmt.Sprintf("%v", recordValue) == fmt.Sprintf("%v", v) {
					return false
				}
			}
			return true
		}
		return true
	default:
		return false
	}
}

// toFloat converts a value to float64 for numeric comparisons
func toFloat(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int64:
		return float64(val)
	case int32:
		return float64(val)
	default:
		return 0
	}
}

// executeAction executes a transition action
func (e *Engine) executeAction(ctx context.Context, transition *Transition, model string, recordID int64) error {
	switch transition.ActionType {
	case "update_fields":
		return e.executeUpdateFields(ctx, transition, model, recordID)
	case "call_method":
		return e.executeCallMethod(ctx, transition, model, recordID)
	case "send_email":
		return e.executeSendEmail(ctx, transition, model, recordID)
	default:
		log.Debug().Str("action_type", transition.ActionType).Msg("Unknown action type")
		return nil
	}
}

// executeUpdateFields updates record fields based on action data
func (e *Engine) executeUpdateFields(ctx context.Context, transition *Transition, model string, recordID int64) error {
	if transition.ActionData == "" {
		return nil
	}

	var updates map[string]interface{}
	if err := json.Unmarshal([]byte(transition.ActionData), &updates); err != nil {
		return fmt.Errorf("failed to parse action data: %w", err)
	}

	// Build UPDATE query dynamically
	// This is simplified - in production, use proper ORM operations
	log.Debug().
		Str("model", model).
		Int64("record_id", recordID).
		Interface("updates", updates).
		Msg("Would update fields (not implemented)")

	return nil
}

// executeCallMethod calls a method on the record (placeholder)
func (e *Engine) executeCallMethod(ctx context.Context, transition *Transition, model string, recordID int64) error {
	log.Debug().
		Str("model", model).
		Int64("record_id", recordID).
		Str("action_data", transition.ActionData).
		Msg("Would call method (not implemented)")
	return nil
}

// executeSendEmail sends an email notification (placeholder)
func (e *Engine) executeSendEmail(ctx context.Context, transition *Transition, model string, recordID int64) error {
	log.Debug().
		Str("model", model).
		Int64("record_id", recordID).
		Str("action_data", transition.ActionData).
		Msg("Would send email (not implemented)")
	return nil
}

// getUserGroups retrieves group IDs for a user
func (e *Engine) getUserGroups(ctx context.Context, userID int64) ([]int64, error) {
	if e.dbPool == nil {
		// Return empty groups if no database pool (testing)
		return []int64{}, nil
	}
	rows, err := e.dbPool.Query(ctx, `
		SELECT gid FROM res_groups_users_rel WHERE uid = $1
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []int64
	for rows.Next() {
		var gid int64
		if rows.Scan(&gid) == nil {
			groups = append(groups, gid)
		}
	}
	return groups, nil
}

// hasCommonGroup checks if there's any overlap between two group ID slices
func hasCommonGroup(allowed, userGroups []int64) bool {
	for _, a := range allowed {
		for _, u := range userGroups {
			if a == u {
				return true
			}
		}
	}
	return false
}
