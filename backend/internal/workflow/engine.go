package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"

	"github.com/rs/zerolog/log"
)

// State represents a workflow state
type State struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`  // Value stored in records
	Label       string `json:"label"` // Display label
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
	CreatedAt    string `json:"create_date"`
}

// Engine executes workflow transitions
type Engine struct {
	dbPool *db.Pool
	// reg is the model registry transition effects write through. It is
	// explicit rather than read from the global singleton at the point of use:
	// the global is only populated by whichever packages happen to have been
	// imported, so an effect could silently find no models at all.
	reg *registry.Registry
}

// NewEngine creates a new workflow engine backed by the global model registry.
func NewEngine(dbPool *db.Pool) *Engine {
	return &Engine{dbPool: dbPool, reg: registry.GetRegistry()}
}

// NewEngineWithRegistry creates a workflow engine that resolves models through
// the given registry, for callers that already hold one.
func NewEngineWithRegistry(dbPool *db.Pool, reg *registry.Registry) *Engine {
	if reg == nil {
		reg = registry.GetRegistry()
	}
	return &Engine{dbPool: dbPool, reg: reg}
}

// registryOrGlobal returns the engine's registry, falling back to the global one
// for an Engine built as a zero value.
func (e *Engine) registryOrGlobal() *registry.Registry {
	if e.reg != nil {
		return e.reg
	}
	return registry.GetRegistry()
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

	// The state write, the effect and the history row are one unit of work: if
	// the effect fails the record's state must not move and no history row may
	// claim the transition happened. An engine without a pool is used only for
	// validation in unit tests, so there is nothing to persist.
	if e.dbPool == nil {
		return nil
	}

	err := e.dbPool.RunInTransaction(ctx, func(tx *db.Transaction) error {
		txPool := tx.Pool()

		// Rebind the caller's environment to the transaction-bound pool, as
		// the REST and JSON-RPC call paths do. A call_method effect reaches the
		// database through the environment (model methods receive only a
		// context), so without this its writes would run on the pool captured
		// at registration -- a second connection that cannot see the state
		// write and is not rolled back with it. That is a transition that
		// commits partially; with the rebind every effect joins the one unit
		// of work.
		txCtx := ctx
		if envObj, ok := env.FromContext(ctx); ok && envObj != nil {
			txCtx = env.WithEnv(ctx, envObj.WithDB(txPool))
		}

		if err := e.writeState(txCtx, txPool, workflow, recordID, toState); err != nil {
			return fmt.Errorf("failed to update state: %w", err)
		}

		if transition.ActionType != "" {
			if err := e.executeAction(txCtx, txPool, transition, workflow.Model, recordID); err != nil {
				return fmt.Errorf("transition action %s failed: %w", transition.ActionType, err)
			}
		}

		if err := e.recordHistory(txCtx, txPool, workflow, recordID, fromState, toState, transition.ID, userID, reason); err != nil {
			return fmt.Errorf("failed to record workflow history: %w", err)
		}
		return nil
	})
	if err != nil {
		log.Error().Err(err).
			Str("model", workflow.Model).
			Int64("record_id", recordID).
			Str("from", fromState).
			Str("to", toState).
			Msg("Workflow transition rolled back")
		return err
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

// writeState sets the workflow's state field on the record through the ORM, so
// field access, selection validation, computed recomputation and the audit
// columns all apply to a state change exactly as they do to any other write.
func (e *Engine) writeState(ctx context.Context, dbPool *db.Pool, workflow *Workflow, recordID int64, toState string) error {
	reg := e.registryOrGlobal()
	modelDef, ok := reg.Get(workflow.Model)
	if !ok {
		return fmt.Errorf("model %s not found", workflow.Model)
	}
	recomputeMgr := computed.NewRecomputeManager(dbPool)
	return operations.Write(ctx, dbPool, reg, recomputeMgr, nil, workflow.Model, modelDef.Table(), []int64{recordID},
		map[string]interface{}{workflow.StateField: toState})
}

// GetHistory retrieves transition history for a record
func (e *Engine) GetHistory(ctx context.Context, model string, recordID int64) ([]HistoryEntry, error) {
	rows, err := e.dbPool.Query(ctx, `
		SELECT h.id, h.workflow_id, h.model, h.record_id,
		       COALESCE(h.from_state, ''), h.to_state,
		       COALESCE(h.transition_id, 0), COALESCE(h.user_id, 0),
		       COALESCE(h.reason, ''), h.create_date::text
		FROM ir_workflow_history h
		WHERE h.model = $1 AND h.record_id = $2
		ORDER BY h.create_date DESC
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
func (e *Engine) recordHistory(ctx context.Context, dbPool *db.Pool, workflow *Workflow, recordID int64, fromState, toState string, transitionID, userID int64, reason string) error {
	if dbPool == nil {
		// Skip history recording if no database pool (testing)
		return nil
	}
	_, err := dbPool.Exec(ctx, `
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
func (e *Engine) executeAction(ctx context.Context, dbPool *db.Pool, transition *Transition, model string, recordID int64) error {
	switch transition.ActionType {
	case "update_fields":
		return e.executeUpdateFields(ctx, dbPool, transition, model, recordID)
	case "call_method":
		return e.executeCallMethod(ctx, dbPool, transition, model, recordID)
	case "send_email":
		return e.executeSendEmail(ctx, dbPool, transition, model, recordID)
	default:
		log.Debug().Str("action_type", transition.ActionType).Msg("Unknown action type")
		return nil
	}
}

// executeUpdateFields writes the transition's action data onto the record.
//
// ActionData is a JSON object of field -> value, e.g. {"state": "done"}. The
// write goes through the ORM rather than a hand-built UPDATE so that record
// rules, field-level access, selection validation, computed-field
// recomputation and the write_date/write_uid audit trail all still apply -- a
// workflow effect is a write like any other and must not be a way around them.
func (e *Engine) executeUpdateFields(ctx context.Context, dbPool *db.Pool, transition *Transition, model string, recordID int64) error {
	if transition.ActionData == "" {
		return nil
	}

	var updates map[string]interface{}
	if err := json.Unmarshal([]byte(transition.ActionData), &updates); err != nil {
		return fmt.Errorf("failed to parse action data: %w", err)
	}
	if len(updates) == 0 {
		return nil
	}

	reg := e.registryOrGlobal()
	modelDef, ok := reg.Get(model)
	if !ok {
		return fmt.Errorf("model %s not found", model)
	}

	if err := operations.Write(ctx, dbPool, reg, nil, nil, model, modelDef.Table(), []int64{recordID}, updates); err != nil {
		return fmt.Errorf("update_fields on %s(%d): %w", model, recordID, err)
	}

	log.Info().
		Str("model", model).
		Int64("record_id", recordID).
		Interface("updates", updates).
		Msg("Workflow transition updated fields")
	return nil
}

// executeCallMethod invokes a registered model method on the record.
//
// ActionData names the method, either bare ("action_confirm") or as a JSON
// object {"method": "action_confirm", "args": [...], "kwargs": {...}} when the
// call takes arguments. Dispatch goes through operations.Call, which is the
// same path the JSON-RPC layer uses and which enforces the caller's write
// access to the model.
func (e *Engine) executeCallMethod(ctx context.Context, dbPool *db.Pool, transition *Transition, model string, recordID int64) error {
	if transition.ActionData == "" {
		return nil
	}

	method, args, kwargs, err := parseCallMethodAction(transition.ActionData)
	if err != nil {
		return err
	}
	if method == "" {
		return fmt.Errorf("call_method action on transition %d names no method", transition.ID)
	}

	reg := e.registryOrGlobal()
	if _, err := operations.Call(ctx, dbPool, reg, model, method, []int64{recordID}, args, kwargs); err != nil {
		return fmt.Errorf("call_method %s.%s(%d): %w", model, method, recordID, err)
	}

	log.Info().
		Str("model", model).
		Int64("record_id", recordID).
		Str("method", method).
		Msg("Workflow transition called method")
	return nil
}

// parseCallMethodAction reads a call_method action's data. A bare string is the
// method name; a JSON object may also carry positional and keyword arguments.
func parseCallMethodAction(actionData string) (method string, args []interface{}, kwargs map[string]interface{}, err error) {
	trimmed := strings.TrimSpace(actionData)
	if trimmed == "" {
		return "", nil, nil, nil
	}
	if !strings.HasPrefix(trimmed, "{") {
		return trimmed, nil, nil, nil
	}

	var spec struct {
		Method string                 `json:"method"`
		Args   []interface{}          `json:"args"`
		Kwargs map[string]interface{} `json:"kwargs"`
	}
	if err := json.Unmarshal([]byte(trimmed), &spec); err != nil {
		return "", nil, nil, fmt.Errorf("failed to parse call_method action data: %w", err)
	}
	return spec.Method, spec.Args, spec.Kwargs, nil
}

// parseSendEmailAction reads a send_email action's data. The body is the
// message that will be posted on the record and is required: a transition
// whose action data carries no "body" fails rather than posting an empty
// message.
func parseSendEmailAction(actionData string) (string, error) {
	trimmed := strings.TrimSpace(actionData)
	if trimmed == "" {
		return "", fmt.Errorf("send_email action names no body")
	}

	var spec struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal([]byte(trimmed), &spec); err != nil {
		return "", fmt.Errorf("failed to parse send_email action data: %w", err)
	}
	if spec.Body == "" {
		return "", fmt.Errorf("send_email action names no body")
	}
	return spec.Body, nil
}

// executeSendEmail posts a mail.message on the transitioned record through the
// model's message_post method (registered in internal/models/mail_methods.go),
// the same method a JSON-RPC or REST message_post call reaches. The message
// carries the transition's "body" action data, message_type "notification" and
// subtype mail.mt_note, and message_post stamps the acting user's partner as the
// author.
//
// Nothing is delivered by e-mail: godo has no mail.mail model, no mail.template
// and no SMTP or outgoing mail server, so this records an in-app notification on
// the record's thread and nothing leaves the server. A model that is not a
// mail-thread model has no message_post, so a send_email transition on it fails
// with an error naming the missing method -- the caller treats an action error
// as fatal to the transition, so the state write and the history row roll back
// rather than the transition reporting success for a message nobody can see.
func (e *Engine) executeSendEmail(ctx context.Context, dbPool *db.Pool, transition *Transition, model string, recordID int64) error {
	body, err := parseSendEmailAction(transition.ActionData)
	if err != nil {
		return fmt.Errorf("transition %d on %s(%d): %w", transition.ID, model, recordID, err)
	}

	reg := e.registryOrGlobal()
	kwargs := map[string]interface{}{
		"body":          body,
		"message_type":  "notification",
		"subtype_xmlid": "mail.mt_note",
	}
	if _, err := operations.Call(ctx, dbPool, reg, model, "message_post", []int64{recordID}, nil, kwargs); err != nil {
		return fmt.Errorf("send_email could not post a message on %s(%d) (transition %d): %w",
			model, recordID, transition.ID, err)
	}

	log.Info().
		Str("model", model).
		Int64("record_id", recordID).
		Msg("Workflow transition posted a message")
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
