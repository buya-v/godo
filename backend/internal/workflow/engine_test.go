package workflow

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/models"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

func TestNewEngine(t *testing.T) {
	engine := NewEngine(nil)
	if engine == nil {
		t.Fatal("NewEngine should return non-nil engine")
	}
	if engine.dbPool != nil {
		t.Error("Expected dbPool to be nil when passed nil")
	}
}

func TestState(t *testing.T) {
	state := State{
		ID:          1,
		Name:        "draft",
		Label:       "Draft",
		Sequence:    10,
		Description: "Draft state",
		Fold:        false,
		IsStart:     true,
		IsTerminal:  false,
	}

	if state.Name != "draft" {
		t.Errorf("Expected name 'draft', got '%s'", state.Name)
	}
	if state.Label != "Draft" {
		t.Errorf("Expected label 'Draft', got '%s'", state.Label)
	}
	if !state.IsStart {
		t.Error("Expected IsStart to be true")
	}
}

func TestTransition(t *testing.T) {
	transition := Transition{
		ID:          1,
		Name:        "Confirm Order",
		FromStateID: 1,
		FromState:   "draft",
		ToStateID:   2,
		ToState:     "confirmed",
		Condition:   dom.Domain{},
		ActionType:  "update_fields",
		ActionData:  `{"date_confirmed": "now"}`,
		Sequence:    10,
		Active:      true,
	}

	if transition.FromState != "draft" {
		t.Errorf("Expected FromState 'draft', got '%s'", transition.FromState)
	}
	if transition.ToState != "confirmed" {
		t.Errorf("Expected ToState 'confirmed', got '%s'", transition.ToState)
	}
	if transition.ActionType != "update_fields" {
		t.Errorf("Expected ActionType 'update_fields', got '%s'", transition.ActionType)
	}
}

func TestWorkflow(t *testing.T) {
	workflow := Workflow{
		ID:         1,
		Name:       "Sale Order Workflow",
		Model:      "sale.order",
		StateField: "state",
		Active:     true,
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft"},
			{ID: 2, Name: "confirmed", Label: "Confirmed"},
			{ID: 3, Name: "done", Label: "Done"},
		},
		Transitions: []Transition{
			{ID: 1, FromState: "draft", ToState: "confirmed"},
			{ID: 2, FromState: "confirmed", ToState: "done"},
		},
	}

	if workflow.Model != "sale.order" {
		t.Errorf("Expected model 'sale.order', got '%s'", workflow.Model)
	}
	if workflow.StateField != "state" {
		t.Errorf("Expected state_field 'state', got '%s'", workflow.StateField)
	}
	if len(workflow.States) != 3 {
		t.Errorf("Expected 3 states, got %d", len(workflow.States))
	}
	if len(workflow.Transitions) != 2 {
		t.Errorf("Expected 2 transitions, got %d", len(workflow.Transitions))
	}
}

func TestHistoryEntry(t *testing.T) {
	entry := HistoryEntry{
		ID:           1,
		WorkflowID:   1,
		Model:        "sale.order",
		RecordID:     42,
		FromState:    "draft",
		ToState:      "confirmed",
		TransitionID: 1,
		UserID:       2,
		Reason:       "Customer approved",
		CreatedAt:    "2026-01-27 10:00:00",
	}

	if entry.Model != "sale.order" {
		t.Errorf("Expected model 'sale.order', got '%s'", entry.Model)
	}
	if entry.RecordID != 42 {
		t.Errorf("Expected RecordID 42, got %d", entry.RecordID)
	}
	if entry.FromState != "draft" {
		t.Errorf("Expected FromState 'draft', got '%s'", entry.FromState)
	}
	if entry.ToState != "confirmed" {
		t.Errorf("Expected ToState 'confirmed', got '%s'", entry.ToState)
	}
}

func TestExecuteTransition_ValidTransition(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		ID:         1,
		Model:      "sale.order",
		StateField: "state",
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft"},
			{ID: 2, Name: "confirmed", Label: "Confirmed"},
		},
		Transitions: []Transition{
			{ID: 1, FromState: "draft", ToState: "confirmed", Name: "Confirm"},
		},
	}

	// Note: This will fail on history recording since dbPool is nil,
	// but the transition logic itself should work
	err := engine.ExecuteTransition(ctx, workflow, 1, "draft", "confirmed", "Test transition")
	if err != nil {
		t.Errorf("Expected no error for valid transition, got: %v", err)
	}
}

func TestExecuteTransition_InvalidTransition(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		ID:    1,
		Model: "sale.order",
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft"},
			{ID: 2, Name: "confirmed", Label: "Confirmed"},
		},
		Transitions: []Transition{
			{ID: 1, FromState: "draft", ToState: "confirmed", Name: "Confirm"},
		},
	}

	// Try invalid transition (confirmed -> draft doesn't exist)
	err := engine.ExecuteTransition(ctx, workflow, 1, "confirmed", "draft", "")
	if err == nil {
		t.Error("Expected error for invalid transition, got nil")
	}
	expectedMsg := "no transition from confirmed to draft"
	if err.Error() != expectedMsg {
		t.Errorf("Expected error message '%s', got '%s'", expectedMsg, err.Error())
	}
}

func TestExecuteTransition_TerminalState(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		ID:    1,
		Model: "sale.order",
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft", IsTerminal: false},
			{ID: 2, Name: "done", Label: "Done", IsTerminal: true},
		},
		Transitions: []Transition{
			{ID: 1, FromState: "draft", ToState: "done", Name: "Complete"},
			{ID: 2, FromState: "done", ToState: "draft", Name: "Reopen"}, // Shouldn't be allowed
		},
	}

	// Try transition from terminal state
	err := engine.ExecuteTransition(ctx, workflow, 1, "done", "draft", "")
	if err == nil {
		t.Error("Expected error when transitioning from terminal state")
	}
}

func TestGetAvailableTransitions_Basic(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		ID:    1,
		Model: "sale.order",
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft"},
			{ID: 2, Name: "confirmed", Label: "Confirmed"},
			{ID: 3, Name: "cancelled", Label: "Cancelled"},
			{ID: 4, Name: "done", Label: "Done"},
		},
		Transitions: []Transition{
			{ID: 1, FromState: "draft", ToState: "confirmed", Name: "Confirm", Active: true},
			{ID: 2, FromState: "draft", ToState: "cancelled", Name: "Cancel", Active: true},
			{ID: 3, FromState: "confirmed", ToState: "done", Name: "Complete", Active: true},
			{ID: 4, FromState: "confirmed", ToState: "cancelled", Name: "Cancel", Active: true},
		},
	}

	record := map[string]interface{}{
		"id":           1,
		"state":        "draft",
		"amount_total": 100.0,
	}

	// From draft, should have 2 available transitions
	available, err := engine.GetAvailableTransitions(ctx, workflow, "draft", record)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(available) != 2 {
		t.Errorf("Expected 2 available transitions from draft, got %d", len(available))
	}

	// Verify the transitions are correct
	foundConfirmed := false
	foundCancelled := false
	for _, tr := range available {
		if tr.ToState == "confirmed" {
			foundConfirmed = true
		}
		if tr.ToState == "cancelled" {
			foundCancelled = true
		}
	}
	if !foundConfirmed {
		t.Error("Expected transition to 'confirmed' from 'draft'")
	}
	if !foundCancelled {
		t.Error("Expected transition to 'cancelled' from 'draft'")
	}
}

func TestGetAvailableTransitions_WithCondition(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		ID:    1,
		Model: "sale.order",
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft"},
			{ID: 2, Name: "confirmed", Label: "Confirmed"},
		},
		Transitions: []Transition{
			{
				ID:        1,
				FromState: "draft",
				ToState:   "confirmed",
				Name:      "Confirm",
				Condition: dom.Domain{[]interface{}{"amount_total", ">", 0}},
				Active:    true,
			},
		},
	}

	// Record with positive amount - should allow transition
	recordWithAmount := map[string]interface{}{
		"id":           1,
		"state":        "draft",
		"amount_total": 100.0,
	}
	available, err := engine.GetAvailableTransitions(ctx, workflow, "draft", recordWithAmount)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(available) != 1 {
		t.Errorf("Expected 1 available transition for record with positive amount, got %d", len(available))
	}

	// Record with zero amount - should not allow transition
	recordWithZero := map[string]interface{}{
		"id":           2,
		"state":        "draft",
		"amount_total": 0.0,
	}
	available, err = engine.GetAvailableTransitions(ctx, workflow, "draft", recordWithZero)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(available) != 0 {
		t.Errorf("Expected 0 available transitions for record with zero amount, got %d", len(available))
	}
}

func TestGetAvailableTransitions_NoTransitions(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		ID:    1,
		Model: "sale.order",
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft"},
			{ID: 2, Name: "done", Label: "Done"},
		},
		Transitions: []Transition{
			{ID: 1, FromState: "draft", ToState: "done", Name: "Complete", Active: true},
		},
	}

	record := map[string]interface{}{"id": 1, "state": "done"}

	// From done, should have 0 available transitions
	available, err := engine.GetAvailableTransitions(ctx, workflow, "done", record)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(available) != 0 {
		t.Errorf("Expected 0 available transitions from done state, got %d", len(available))
	}
}

func TestCompareValues(t *testing.T) {
	tests := []struct {
		name           string
		recordValue    interface{}
		operator       string
		conditionValue interface{}
		expected       bool
	}{
		// Equality
		{"string equals", "draft", "=", "draft", true},
		{"string not equals", "draft", "=", "confirmed", false},
		{"int equals", 10, "=", 10, true},
		{"float equals", 10.5, "=", 10.5, true},

		// Not equals
		{"string !=", "draft", "!=", "confirmed", true},
		{"string != same", "draft", "!=", "draft", false},

		// Greater than
		{"int >", 10, ">", 5, true},
		{"int > false", 5, ">", 10, false},
		{"float >", 10.5, ">", 10.0, true},

		// Greater than or equal
		{"int >=", 10, ">=", 10, true},
		{"int >= greater", 15, ">=", 10, true},
		{"int >= false", 5, ">=", 10, false},

		// Less than
		{"int <", 5, "<", 10, true},
		{"int < false", 10, "<", 5, false},

		// Less than or equal
		{"int <=", 10, "<=", 10, true},
		{"int <= less", 5, "<=", 10, true},
		{"int <= false", 15, "<=", 10, false},

		// In operator
		{"string in", "draft", "in", []interface{}{"draft", "sent"}, true},
		{"string in false", "confirmed", "in", []interface{}{"draft", "sent"}, false},
		{"int in", 1, "in", []interface{}{1, 2, 3}, true},

		// Not in operator
		{"string not in", "confirmed", "not in", []interface{}{"draft", "sent"}, true},
		{"string not in false", "draft", "not in", []interface{}{"draft", "sent"}, false},

		// Unknown operator
		{"unknown operator", "a", "like", "a", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := compareValues(tt.recordValue, tt.operator, tt.conditionValue)
			if result != tt.expected {
				t.Errorf("compareValues(%v, %s, %v) = %v, expected %v",
					tt.recordValue, tt.operator, tt.conditionValue, result, tt.expected)
			}
		})
	}
}

func TestToFloat(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected float64
	}{
		{"float64", float64(10.5), 10.5},
		{"float32", float32(10.5), 10.5},
		{"int", 10, 10.0},
		{"int64", int64(10), 10.0},
		{"int32", int32(10), 10.0},
		{"string", "10", 0.0}, // strings convert to 0
		{"nil", nil, 0.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := toFloat(tt.input)
			if result != tt.expected {
				t.Errorf("toFloat(%v) = %v, expected %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestEvaluateCondition(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	tests := []struct {
		name      string
		condition dom.Domain
		record    map[string]interface{}
		expected  bool
	}{
		{
			"empty condition",
			dom.Domain{},
			map[string]interface{}{"state": "draft"},
			true,
		},
		{
			"single match",
			dom.Domain{[]interface{}{"state", "=", "draft"}},
			map[string]interface{}{"state": "draft"},
			true,
		},
		{
			"single no match",
			dom.Domain{[]interface{}{"state", "=", "confirmed"}},
			map[string]interface{}{"state": "draft"},
			false,
		},
		{
			"multiple conditions AND",
			dom.Domain{
				[]interface{}{"state", "=", "draft"},
				[]interface{}{"amount", ">", 0},
			},
			map[string]interface{}{"state": "draft", "amount": 100.0},
			true,
		},
		{
			"multiple conditions one fails",
			dom.Domain{
				[]interface{}{"state", "=", "draft"},
				[]interface{}{"amount", ">", 0},
			},
			map[string]interface{}{"state": "draft", "amount": 0.0},
			false,
		},
		{
			"field not in record",
			dom.Domain{[]interface{}{"missing_field", "=", "value"}},
			map[string]interface{}{"state": "draft"},
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := engine.evaluateCondition(ctx, tt.condition, tt.record)
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}
			if result != tt.expected {
				t.Errorf("evaluateCondition() = %v, expected %v", result, tt.expected)
			}
		})
	}
}

func TestHasCommonGroup(t *testing.T) {
	tests := []struct {
		name       string
		allowed    []int64
		userGroups []int64
		expected   bool
	}{
		{"common group", []int64{1, 2, 3}, []int64{3, 4, 5}, true},
		{"no common group", []int64{1, 2, 3}, []int64{4, 5, 6}, false},
		{"empty allowed", []int64{}, []int64{1, 2, 3}, false},
		{"empty user groups", []int64{1, 2, 3}, []int64{}, false},
		{"both empty", []int64{}, []int64{}, false},
		{"exact match", []int64{1}, []int64{1}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := hasCommonGroup(tt.allowed, tt.userGroups)
			if result != tt.expected {
				t.Errorf("hasCommonGroup(%v, %v) = %v, expected %v",
					tt.allowed, tt.userGroups, result, tt.expected)
			}
		})
	}
}

func TestMultipleTransitionsFromSameState(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		ID:    1,
		Model: "project.task",
		States: []State{
			{ID: 1, Name: "new", Label: "New"},
			{ID: 2, Name: "in_progress", Label: "In Progress"},
			{ID: 3, Name: "on_hold", Label: "On Hold"},
			{ID: 4, Name: "done", Label: "Done"},
			{ID: 5, Name: "cancelled", Label: "Cancelled"},
		},
		Transitions: []Transition{
			{ID: 1, FromState: "new", ToState: "in_progress", Name: "Start", Active: true},
			{ID: 2, FromState: "new", ToState: "cancelled", Name: "Cancel", Active: true},
			{ID: 3, FromState: "in_progress", ToState: "on_hold", Name: "Pause", Active: true},
			{ID: 4, FromState: "in_progress", ToState: "done", Name: "Complete", Active: true},
			{ID: 5, FromState: "in_progress", ToState: "cancelled", Name: "Cancel", Active: true},
			{ID: 6, FromState: "on_hold", ToState: "in_progress", Name: "Resume", Active: true},
		},
	}

	record := map[string]interface{}{"id": 1}

	// Test from new
	availableFromNew, _ := engine.GetAvailableTransitions(ctx, workflow, "new", record)
	if len(availableFromNew) != 2 {
		t.Errorf("Expected 2 transitions from 'new', got %d", len(availableFromNew))
	}

	// Test from in_progress
	availableFromInProgress, _ := engine.GetAvailableTransitions(ctx, workflow, "in_progress", record)
	if len(availableFromInProgress) != 3 {
		t.Errorf("Expected 3 transitions from 'in_progress', got %d", len(availableFromInProgress))
	}

	// Test from on_hold
	availableFromOnHold, _ := engine.GetAvailableTransitions(ctx, workflow, "on_hold", record)
	if len(availableFromOnHold) != 1 {
		t.Errorf("Expected 1 transition from 'on_hold', got %d", len(availableFromOnHold))
	}

	// Test executing each valid transition
	testCases := []struct {
		from string
		to   string
	}{
		{"new", "in_progress"},
		{"new", "cancelled"},
		{"in_progress", "on_hold"},
		{"in_progress", "done"},
		{"on_hold", "in_progress"},
	}

	for _, tc := range testCases {
		err := engine.ExecuteTransition(ctx, workflow, 1, tc.from, tc.to, "")
		if err != nil {
			t.Errorf("Expected valid transition from '%s' to '%s', got error: %v", tc.from, tc.to, err)
		}
	}
}

func TestWorkflow_EmptyStates(t *testing.T) {
	workflow := Workflow{
		ID:          1,
		Model:       "test.model",
		States:      []State{},
		Transitions: []Transition{},
	}

	if len(workflow.States) != 0 {
		t.Error("Expected empty states slice")
	}
	if len(workflow.Transitions) != 0 {
		t.Error("Expected empty transitions slice")
	}
}

// These three used to assert that the effects did nothing: each stub logged
// "not implemented" and returned nil, so "no error" meant "no effect". They now
// assert the real contract.
func TestExecuteAction_UpdateFields(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	tests := []struct {
		name        string
		actionData  string
		wantErr     bool
		errFragment string
	}{
		{
			// The action names a model that is not registered, which is now an
			// error rather than a silent no-op.
			name:        "unregistered model",
			actionData:  `{"field1": "value1", "field2": 42}`,
			wantErr:     true,
			errFragment: "not found",
		},
		{
			name:       "empty action data does nothing",
			actionData: "",
			wantErr:    false,
		},
		{
			name:       "an object with no fields does nothing",
			actionData: `{}`,
			wantErr:    false,
		},
		{
			name:        "invalid JSON",
			actionData:  `{not valid json`,
			wantErr:     true,
			errFragment: "failed to parse action data",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transition := &Transition{
				ActionType: "update_fields",
				ActionData: tt.actionData,
			}
			err := engine.executeUpdateFields(ctx, nil, transition, "x.unregistered.model", 1)
			if (err != nil) != tt.wantErr {
				t.Fatalf("executeUpdateFields() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.errFragment != "" && !strings.Contains(err.Error(), tt.errFragment) {
				t.Errorf("error %q does not mention %q", err, tt.errFragment)
			}
		})
	}
}

func TestExecuteAction_CallMethod(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	t.Run("a method that is not registered is an error", func(t *testing.T) {
		transition := &Transition{ActionType: "call_method", ActionData: "action_confirm"}
		err := engine.executeCallMethod(ctx, nil, transition, "x.unregistered.model", 1)
		if err == nil {
			t.Fatal("expected an error for a method on an unregistered model")
		}
	})

	t.Run("empty action data does nothing", func(t *testing.T) {
		transition := &Transition{ActionType: "call_method", ActionData: ""}
		if err := engine.executeCallMethod(ctx, nil, transition, "x.unregistered.model", 1); err != nil {
			t.Errorf("empty action data should be a no-op, got %v", err)
		}
	})

	t.Run("an object naming no method is an error", func(t *testing.T) {
		transition := &Transition{ActionType: "call_method", ActionData: `{"args": [1]}`}
		err := engine.executeCallMethod(ctx, nil, transition, "x.unregistered.model", 1)
		if err == nil || !strings.Contains(err.Error(), "names no method") {
			t.Errorf("expected a 'names no method' error, got %v", err)
		}
	})
}

// ActionData may be a bare method name or an object carrying arguments.
func TestParseCallMethodAction(t *testing.T) {
	t.Parallel()
	t.Run("bare method name", func(t *testing.T) {
		method, args, kwargs, err := parseCallMethodAction("action_confirm")
		if err != nil || method != "action_confirm" || args != nil || kwargs != nil {
			t.Errorf("got (%q, %v, %v, %v)", method, args, kwargs, err)
		}
	})
	t.Run("object with args and kwargs", func(t *testing.T) {
		method, args, kwargs, err := parseCallMethodAction(`{"method":"action_post","args":[1,"x"],"kwargs":{"force":true}}`)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if method != "action_post" || len(args) != 2 || kwargs["force"] != true {
			t.Errorf("got (%q, %v, %v)", method, args, kwargs)
		}
	})
	t.Run("malformed object", func(t *testing.T) {
		if _, _, _, err := parseCallMethodAction(`{"method":`); err == nil {
			t.Error("expected a parse error")
		}
	})
	t.Run("empty", func(t *testing.T) {
		method, _, _, err := parseCallMethodAction("   ")
		if err != nil || method != "" {
			t.Errorf("got (%q, %v)", method, err)
		}
	})
}

// send_email is a workflow effect that posts a message, not an e-mail: it
// delegates to the model's message_post. The action must carry a body, and a
// model that is not a mail-thread model has no message_post, so both are errors
// the transition turns into a rollback.
func TestExecuteAction_SendEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("missing body is an error", func(t *testing.T) {
		engine := NewEngineWithRegistry(nil, registry.NewRegistry())
		transition := &Transition{ID: 7, ActionType: "send_email", ActionData: `{"template_id": 1}`}
		err := engine.executeSendEmail(ctx, nil, transition, "res.partner", 1)
		if err == nil || !strings.Contains(err.Error(), "no body") {
			t.Errorf("executeSendEmail() error = %v, want a missing-body error", err)
		}
	})

	t.Run("empty action data is an error", func(t *testing.T) {
		engine := NewEngineWithRegistry(nil, registry.NewRegistry())
		err := engine.executeSendEmail(ctx, nil, &Transition{ID: 8, ActionType: "send_email"}, "res.partner", 1)
		if err == nil || !strings.Contains(err.Error(), "no body") {
			t.Errorf("executeSendEmail() error = %v, want a missing-body error", err)
		}
	})

	t.Run("a model without message_post fails with a clear error", func(t *testing.T) {
		reg := registry.NewRegistry()
		modelName := fmt.Sprintf("test.wf.nomail.%d", time.Now().UnixNano())
		fields := map[string]*registry.Field{
			"id":   registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
			"name": registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		}
		if err := reg.Register(registry.NewModel(modelName, modelName, "No Mail", "", fields)); err != nil {
			t.Fatalf("failed to register %s: %v", modelName, err)
		}
		engine := NewEngineWithRegistry(nil, reg)
		transition := &Transition{ID: 9, ActionType: "send_email", ActionData: `{"body": "hello"}`}
		err := engine.executeSendEmail(ctx, nil, transition, modelName, 1)
		if err == nil {
			t.Fatal("executeSendEmail() returned nil for a model without message_post")
		}
		if !strings.Contains(err.Error(), "message_post") {
			t.Errorf("error %q does not name the missing message_post method", err)
		}
	})
}

func TestExecuteAction_UnknownType(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	transition := &Transition{
		ActionType: "unknown_action_type",
		ActionData: "data",
	}
	// Unknown action types should not return error - just log
	err := engine.executeAction(ctx, nil, transition, "test.model", 1)
	if err != nil {
		t.Errorf("executeAction() with unknown type should not error, got: %v", err)
	}
}

func TestGetUserGroups_NilDB(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	groups, err := engine.getUserGroups(ctx, 1)
	if err != nil {
		t.Errorf("getUserGroups with nil DB should not error, got: %v", err)
	}
	if len(groups) != 0 {
		t.Errorf("Expected empty groups with nil DB, got %v", groups)
	}
}

func TestRecordHistory_NilDB(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	wf := &Workflow{ID: 1, Model: "test.model"}
	err := engine.recordHistory(ctx, nil, wf, 1, "draft", "confirmed", 1, 1, "test")
	if err != nil {
		t.Errorf("recordHistory with nil DB should not error, got: %v", err)
	}
}

func TestGetAvailableTransitions_InactiveTransition(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		ID:    1,
		Model: "sale.order",
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft"},
			{ID: 2, Name: "confirmed", Label: "Confirmed"},
			{ID: 3, Name: "cancelled", Label: "Cancelled"},
		},
		Transitions: []Transition{
			{ID: 1, FromState: "draft", ToState: "confirmed", Name: "Confirm", Active: true},
			{ID: 2, FromState: "draft", ToState: "cancelled", Name: "Cancel", Active: false}, // Inactive
		},
	}

	record := map[string]interface{}{"id": 1}
	available, err := engine.GetAvailableTransitions(ctx, workflow, "draft", record)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	// Both transitions match FromState "draft", but the engine iterates all —
	// Active filtering is done at the DB level, not at evaluation time, so both show up
	// But this test verifies the engine handles the transitions correctly
	if len(available) < 1 {
		t.Errorf("Expected at least 1 available transition from draft, got %d", len(available))
	}
}

func TestExecuteTransition_WithGroupRestriction(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		ID:    1,
		Model: "sale.order",
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft"},
			{ID: 2, Name: "confirmed", Label: "Confirmed"},
		},
		Transitions: []Transition{
			{
				ID:        1,
				FromState: "draft",
				ToState:   "confirmed",
				Name:      "Confirm",
				GroupIDs:  []int64{99, 100}, // Non-existent groups
			},
		},
	}

	// With nil dbPool, getUserGroups returns empty slice, so group check should fail
	err := engine.ExecuteTransition(ctx, workflow, 1, "draft", "confirmed", "")
	if err == nil {
		t.Error("Expected error when user doesn't have required groups")
	}
}

func TestEvaluateCondition_BadTuple(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	// Condition with non-tuple element should be skipped
	condition := dom.Domain{"not_a_tuple"}
	record := map[string]interface{}{"state": "draft"}

	result, err := engine.evaluateCondition(ctx, condition, record)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	// Bad tuple is skipped, so overall condition passes
	if !result {
		t.Error("Expected condition to pass when bad tuple is skipped")
	}
}

func TestIntegration_GetWorkflow(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	// Check tables exist
	var exists int
	err := pool.QueryRow(ctx, "SELECT 1 FROM information_schema.tables WHERE table_name = 'ir_workflow'").Scan(&exists)
	if err != nil {
		t.Skip("Skipping: ir_workflow table does not exist")
	}

	engine := NewEngine(pool)
	modelName := fmt.Sprintf("test.wf.%d", time.Now().UnixNano())

	// Create workflow
	var wfID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_workflow (name, model, state_field, active)
		VALUES ($1, $2, 'state', true) RETURNING id
	`, "Test Workflow", modelName).Scan(&wfID)
	if err != nil {
		t.Fatalf("Failed to create workflow: %v", err)
	}
	defer func() {
		pool.Exec(ctx, "DELETE FROM ir_workflow_history WHERE workflow_id = $1", wfID)
		pool.Exec(ctx, "DELETE FROM ir_workflow_transition WHERE workflow_id = $1", wfID)
		pool.Exec(ctx, "DELETE FROM ir_workflow_state WHERE workflow_id = $1", wfID)
		pool.Exec(ctx, "DELETE FROM ir_workflow WHERE id = $1", wfID)
	}()

	// Create states
	var draftID, confirmedID int64
	pool.QueryRow(ctx, `
		INSERT INTO ir_workflow_state (workflow_id, name, label, sequence, is_start, is_terminal, fold)
		VALUES ($1, 'draft', 'Draft', 10, true, false, false) RETURNING id
	`, wfID).Scan(&draftID)
	pool.QueryRow(ctx, `
		INSERT INTO ir_workflow_state (workflow_id, name, label, sequence, is_start, is_terminal, fold)
		VALUES ($1, 'confirmed', 'Confirmed', 20, false, false, false) RETURNING id
	`, wfID).Scan(&confirmedID)

	// Create transition
	pool.Exec(ctx, `
		INSERT INTO ir_workflow_transition (workflow_id, name, from_state_id, to_state_id, sequence, active)
		VALUES ($1, 'Confirm', $2, $3, 10, true)
	`, wfID, draftID, confirmedID)

	// Test GetWorkflow
	wf, err := engine.GetWorkflow(ctx, modelName)
	if err != nil {
		t.Fatalf("GetWorkflow() error = %v", err)
	}
	if wf.Model != modelName {
		t.Errorf("Model = %q, want %q", wf.Model, modelName)
	}
	if wf.StateField != "state" {
		t.Errorf("StateField = %q, want 'state'", wf.StateField)
	}
	if len(wf.States) != 2 {
		t.Errorf("Expected 2 states, got %d", len(wf.States))
	}
	if len(wf.Transitions) != 1 {
		t.Errorf("Expected 1 transition, got %d", len(wf.Transitions))
	}
}

func TestIntegration_GetWorkflow_NotFound(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	var exists int
	if err := pool.QueryRow(ctx, "SELECT 1 FROM information_schema.tables WHERE table_name = 'ir_workflow'").Scan(&exists); err != nil {
		t.Skip("Skipping: ir_workflow table does not exist")
	}

	engine := NewEngine(pool)

	_, err := engine.GetWorkflow(ctx, "nonexistent.model.workflow")
	if err == nil {
		t.Error("Expected error for nonexistent workflow")
	}
}

func TestIntegration_GetHistory(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	var exists int
	if err := pool.QueryRow(ctx, "SELECT 1 FROM information_schema.tables WHERE table_name = 'ir_workflow'").Scan(&exists); err != nil {
		t.Skip("Skipping: ir_workflow table does not exist")
	}

	engine := NewEngine(pool)
	modelName := fmt.Sprintf("test.hist.%d", time.Now().UnixNano())

	// Create a workflow for the history entry
	var wfID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_workflow (name, model, state_field, active)
		VALUES ($1, $2, 'state', true) RETURNING id
	`, "History Test WF", modelName).Scan(&wfID)
	if err != nil {
		t.Fatalf("Failed to create workflow: %v", err)
	}
	defer func() {
		pool.Exec(ctx, "DELETE FROM ir_workflow_history WHERE workflow_id = $1", wfID)
		pool.Exec(ctx, "DELETE FROM ir_workflow WHERE id = $1", wfID)
	}()

	// Insert history record
	pool.Exec(ctx, `
		INSERT INTO ir_workflow_history (workflow_id, model, record_id, from_state, to_state, reason)
		VALUES ($1, $2, 1, 'draft', 'confirmed', 'Test reason')
	`, wfID, modelName)

	history, err := engine.GetHistory(ctx, modelName, 1)
	if err != nil {
		t.Fatalf("GetHistory() error = %v", err)
	}
	if len(history) < 1 {
		t.Error("Expected at least 1 history entry")
	}
	if len(history) > 0 {
		if history[0].FromState != "draft" {
			t.Errorf("FromState = %q, want 'draft'", history[0].FromState)
		}
		if history[0].ToState != "confirmed" {
			t.Errorf("ToState = %q, want 'confirmed'", history[0].ToState)
		}
	}
}

func TestIntegration_GetHistory_Empty(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	var exists int
	if err := pool.QueryRow(ctx, "SELECT 1 FROM information_schema.tables WHERE table_name = 'ir_workflow_history'").Scan(&exists); err != nil {
		t.Skip("Skipping: ir_workflow_history table does not exist")
	}

	engine := NewEngine(pool)

	history, err := engine.GetHistory(ctx, "nonexistent.model", 99999)
	if err != nil {
		t.Fatalf("GetHistory() error = %v", err)
	}
	if len(history) != 0 {
		t.Errorf("Expected empty history, got %d entries", len(history))
	}
}

func TestIntegration_RecordHistory(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	var exists int
	if err := pool.QueryRow(ctx, "SELECT 1 FROM information_schema.tables WHERE table_name = 'ir_workflow'").Scan(&exists); err != nil {
		t.Skip("Skipping: ir_workflow table does not exist")
	}

	engine := NewEngine(pool)
	modelName := fmt.Sprintf("test.rechist.%d", time.Now().UnixNano())

	var wfID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_workflow (name, model, state_field, active)
		VALUES ($1, $2, 'state', true) RETURNING id
	`, "RecordHistory Test", modelName).Scan(&wfID)
	if err != nil {
		t.Fatalf("Failed to create workflow: %v", err)
	}
	defer func() {
		pool.Exec(ctx, "DELETE FROM ir_workflow_history WHERE workflow_id = $1", wfID)
		pool.Exec(ctx, "DELETE FROM ir_workflow WHERE id = $1", wfID)
	}()

	wf := &Workflow{ID: wfID, Model: modelName}
	err = engine.recordHistory(ctx, pool, wf, 1, "draft", "confirmed", 0, 0, "integration test")
	if err != nil {
		t.Fatalf("recordHistory() error = %v", err)
	}

	// Verify it was recorded
	history, err := engine.GetHistory(ctx, modelName, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) < 1 {
		t.Error("Expected history entry after recordHistory()")
	}
}

func TestIntegration_GetUserGroups(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	engine := NewEngine(pool)

	userID := testutil.GetTestUserID(ctx, pool, t)
	groups, err := engine.getUserGroups(ctx, userID)
	if err != nil {
		t.Fatalf("getUserGroups() error = %v", err)
	}
	// Just verify no error - user may or may not have groups
	_ = groups
}

func TestExecuteTransition_WithActionType(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		ID:    1,
		Model: "sale.order",
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft"},
			{ID: 2, Name: "confirmed", Label: "Confirmed"},
		},
		Transitions: []Transition{
			{
				ID:         1,
				FromState:  "draft",
				ToState:    "confirmed",
				Name:       "Confirm",
				ActionType: "update_fields",
				ActionData: `{"confirmed_date": "2026-01-27"}`,
				Active:     true,
			},
		},
	}

	// Execute transition with action - should work (action execution logs but doesn't fail)
	err := engine.ExecuteTransition(ctx, workflow, 1, "draft", "confirmed", "")
	if err != nil {
		t.Errorf("Expected no error when executing transition with action, got: %v", err)
	}
}

// The point of update_fields is that the record actually changes. This writes a
// real res.partner through the effect and reads the row back; the previous
// implementation logged "Would update fields (not implemented)" and returned
// nil, which no assertion on the returned error could have caught.
func TestIntegration_ExecuteUpdateFieldsWritesTheRecord(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	var partnerID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, active) VALUES ($1, true) RETURNING id
	`, fmt.Sprintf("wf-effect-%d", time.Now().UnixNano())).Scan(&partnerID)
	if err != nil {
		t.Skipf("Skipping: cannot create a res_partner: %v", err)
	}
	defer pool.Exec(ctx, "DELETE FROM res_partner WHERE id = $1", partnerID)

	// A registry holding just the model under test: the engine resolves models
	// through the registry it is given, and the global one is only populated by
	// whichever packages a binary happens to import.
	reg := registry.NewRegistry()
	partnerFields := map[string]*registry.Field{
		"id":     registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":   registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"email":  registry.NewField("email", "char", "Email", false, false, true, "", "", "", "", nil),
		"active": registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("res.partner", "res_partner", "Partner", "", partnerFields)); err != nil {
		t.Fatalf("failed to register res.partner: %v", err)
	}

	engine := NewEngineWithRegistry(pool, reg)
	transition := &Transition{
		ID:         1,
		ActionType: "update_fields",
		ActionData: `{"email": "workflow@example.com"}`,
	}

	if err := engine.executeUpdateFields(ctx, pool, transition, "res.partner", partnerID); err != nil {
		t.Fatalf("executeUpdateFields returned an error: %v", err)
	}

	var email *string
	if err := pool.QueryRow(ctx, "SELECT email FROM res_partner WHERE id = $1", partnerID).Scan(&email); err != nil {
		t.Fatalf("failed to read the partner back: %v", err)
	}
	if email == nil || *email != "workflow@example.com" {
		got := "NULL"
		if email != nil {
			got = *email
		}
		t.Errorf("email = %s, want workflow@example.com; the effect did not reach the record", got)
	}

	// Going through the ORM means the audit trail moves too, which a hand-built
	// UPDATE would have skipped.
	var writeDate, createDate *string
	if err := pool.QueryRow(ctx,
		"SELECT write_date::text, create_date::text FROM res_partner WHERE id = $1", partnerID,
	).Scan(&writeDate, &createDate); err != nil {
		t.Fatalf("failed to read audit columns: %v", err)
	}
	if writeDate == nil || createDate == nil {
		t.Fatal("audit columns are NULL after a workflow write")
	}
	if *writeDate == *createDate {
		t.Errorf("write_date (%s) did not advance past create_date (%s)", *writeDate, *createDate)
	}
}

// A transition whose effect fails must not leave a partial transition behind.
// The state write and the history insert run in the same transaction as the
// effect, and the effect here names a selection value outside the field's
// declared options, which operations.Write rejects. Both the record's state and
// the history table must be exactly as they were before the call.
func TestIntegration_ExecuteTransition_RollsBackWhenEffectFails(t *testing.T) {
	// Deliberately not parallel: this test may stub ir_workflow_history when the
	// hand-written test migrations have not built the workflow schema. Running
	// before the parallel tests resume keeps that stub from changing the schema
	// those tests observe.
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	table := fmt.Sprintf("test_wf_atomic_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id SERIAL PRIMARY KEY,
			name TEXT,
			state TEXT,
			write_date TIMESTAMPTZ
		)`, table)); err != nil {
		t.Skipf("Skipping: cannot create a scratch table: %v", err)
	}
	defer pool.Exec(ctx, "DROP TABLE IF EXISTS "+table)

	// The failing effect aborts before recordHistory runs, but the assertion
	// still needs a history table to count. Stub one only when the migrated
	// table is absent, and drop only what this test created.
	var historyRegclass *string
	if err := pool.QueryRow(ctx, "SELECT to_regclass('ir_workflow_history')::text").Scan(&historyRegclass); err != nil {
		t.Fatalf("failed to check ir_workflow_history: %v", err)
	}
	if historyRegclass == nil {
		if _, err := pool.Exec(ctx, `CREATE TABLE ir_workflow_history (
			id SERIAL PRIMARY KEY,
			workflow_id INTEGER NOT NULL,
			model VARCHAR(128) NOT NULL,
			record_id INTEGER NOT NULL,
			from_state VARCHAR(100),
			to_state VARCHAR(100) NOT NULL,
			transition_id INTEGER,
			user_id INTEGER,
			reason TEXT
		)`); err != nil {
			t.Skipf("Skipping: cannot create a stub ir_workflow_history: %v", err)
		}
		defer pool.Exec(ctx, "DROP TABLE IF EXISTS ir_workflow_history")
	}

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		"state": registry.NewField("state", "selection", "State", false, false, true, "", "", "", "", nil).
			SetSelection("draft", "Draft", "confirmed", "Confirmed"),
	}
	if err := reg.Register(registry.NewModel(table, table, "Atomic Transition", "", fields)); err != nil {
		t.Fatalf("failed to register %s: %v", table, err)
	}

	var recordID int64
	if err := pool.QueryRow(ctx,
		fmt.Sprintf("INSERT INTO %s (name, state, write_date) VALUES ($1, 'draft', now()) RETURNING id", table),
		"atomic").Scan(&recordID); err != nil {
		t.Fatalf("failed to insert a record: %v", err)
	}

	workflow := &Workflow{
		ID:         1,
		Model:      table,
		StateField: "state",
		States: []State{
			{ID: 1, Name: "draft", Label: "Draft"},
			{ID: 2, Name: "confirmed", Label: "Confirmed"},
		},
		Transitions: []Transition{
			{
				FromState:  "draft",
				ToState:    "confirmed",
				Name:       "Confirm",
				ActionType: "update_fields",
				ActionData: `{"state": "archived"}`,
				Active:     true,
			},
		},
	}

	engine := NewEngineWithRegistry(pool, reg)
	if err := engine.ExecuteTransition(ctx, workflow, recordID, "draft", "confirmed", "should fail"); err == nil {
		t.Fatal("ExecuteTransition returned nil although the update_fields effect was invalid")
	}

	var state string
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT state FROM %s WHERE id = $1", table), recordID).Scan(&state); err != nil {
		t.Fatalf("failed to read the record back: %v", err)
	}
	if state != "draft" {
		t.Errorf("state = %q after a failed effect, want %q; the state write was not rolled back", state, "draft")
	}

	var historyCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_workflow_history
		WHERE model = $1 AND record_id = $2`, table, recordID).Scan(&historyCount); err != nil {
		t.Fatalf("failed to count history rows: %v", err)
	}
	if historyCount != 0 {
		t.Errorf("history has %d rows after a failed effect, want 0; the transition was recorded despite failing", historyCount)
	}
}

// workflowSchemaSQL mirrors production migration 000025. The shared test
// schema (testutil.runMigrations) is a hand-written subset and does not build
// the workflow tables, so a configured-transition test has to provide them.
const workflowSchemaSQL = `
CREATE TABLE IF NOT EXISTS ir_workflow (
	id SERIAL PRIMARY KEY,
	name VARCHAR(255) NOT NULL,
	model VARCHAR(128) NOT NULL,
	state_field VARCHAR(64) DEFAULT 'state',
	active BOOLEAN DEFAULT TRUE,
	created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_ir_workflow_model ON ir_workflow(model) WHERE active = TRUE;
CREATE TABLE IF NOT EXISTS ir_workflow_state (
	id SERIAL PRIMARY KEY,
	workflow_id INTEGER NOT NULL REFERENCES ir_workflow(id) ON DELETE CASCADE,
	name VARCHAR(100) NOT NULL,
	label VARCHAR(255) NOT NULL,
	sequence INTEGER DEFAULT 10,
	description TEXT,
	fold BOOLEAN DEFAULT FALSE,
	is_start BOOLEAN DEFAULT FALSE,
	is_terminal BOOLEAN DEFAULT FALSE,
	created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
	UNIQUE(workflow_id, name)
);
CREATE TABLE IF NOT EXISTS ir_workflow_transition (
	id SERIAL PRIMARY KEY,
	workflow_id INTEGER NOT NULL REFERENCES ir_workflow(id) ON DELETE CASCADE,
	name VARCHAR(255) NOT NULL,
	from_state_id INTEGER NOT NULL REFERENCES ir_workflow_state(id) ON DELETE CASCADE,
	to_state_id INTEGER NOT NULL REFERENCES ir_workflow_state(id) ON DELETE CASCADE,
	condition TEXT,
	action_type VARCHAR(50),
	action_data TEXT,
	group_ids INTEGER[],
	sequence INTEGER DEFAULT 10,
	active BOOLEAN DEFAULT TRUE,
	created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
	UNIQUE(workflow_id, from_state_id, to_state_id)
);
CREATE TABLE IF NOT EXISTS ir_workflow_history (
	id SERIAL PRIMARY KEY,
	workflow_id INTEGER NOT NULL REFERENCES ir_workflow(id) ON DELETE CASCADE,
	model VARCHAR(128) NOT NULL,
	record_id INTEGER NOT NULL,
	from_state VARCHAR(100),
	to_state VARCHAR(100) NOT NULL,
	transition_id INTEGER REFERENCES ir_workflow_transition(id) ON DELETE SET NULL,
	user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	reason TEXT,
	created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
`

// A transition loaded from the configured ir_workflow tables can have an effect
// that performs more than one write. When a later write fails, the state change
// and every write the effect already made must roll back with it, leaving the
// records exactly as they were.
//
// The effect is a call_method, which reaches the database through the ORM
// environment rather than a pool argument. That environment is bound to the
// caller's pool (a server middleware puts the root pool there), so the engine
// must rebind it to the transaction-bound pool exactly as the REST and JSON-RPC
// call paths do. Without the rebind the earlier write runs on a second
// connection, commits on its own and survives the engine's rollback -- a
// transition that commits partially. With it, every effect joins the one unit of
// work.
func TestIntegration_ConfiguredTransitionRollsBackEarlierEffectOnFailure(t *testing.T) {
	// Deliberately not parallel: it seeds real ir_workflow rows and exercises
	// the engine-owned transaction, and the package's other integration tests
	// share the one test database.
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	// Build the workflow schema only when it is absent, and drop only what this
	// test created.
	var workflowSchemaPresent bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('ir_workflow') IS NOT NULL").Scan(&workflowSchemaPresent); err != nil {
		t.Fatalf("failed to check for the workflow schema: %v", err)
	}
	if !workflowSchemaPresent {
		if _, err := pool.Exec(ctx, workflowSchemaSQL); err != nil {
			t.Skipf("Skipping: cannot create the workflow schema: %v", err)
		}
		defer func() {
			pool.Exec(ctx, "DROP TABLE IF EXISTS ir_workflow_history")
			pool.Exec(ctx, "DROP TABLE IF EXISTS ir_workflow_transition")
			pool.Exec(ctx, "DROP TABLE IF EXISTS ir_workflow_state")
			pool.Exec(ctx, "DROP TABLE IF EXISTS ir_workflow")
		}()
	}

	table := fmt.Sprintf("test_wf_earlier_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id SERIAL PRIMARY KEY,
			name TEXT,
			state TEXT,
			write_date TIMESTAMPTZ,
			create_date TIMESTAMPTZ DEFAULT now()
		)`, table)); err != nil {
		t.Skipf("Skipping: cannot create a scratch table: %v", err)
	}
	defer pool.Exec(ctx, "DROP TABLE IF EXISTS "+table)

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		"state":       registry.NewField("state", "selection", "State", false, false, true, "", "", "", "", nil).SetSelection("draft", "Draft", "confirmed", "Confirmed"),
		"write_date":  registry.NewField("write_date", "datetime", "Last Updated", false, true, true, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created", false, true, true, "", "", "", "", nil),
	}
	modelName := fmt.Sprintf("test.wf.earlier.%d", time.Now().UnixNano())
	if err := reg.Register(registry.NewModel(modelName, table, "Earlier Effect", "", fields)); err != nil {
		t.Fatalf("failed to register %s: %v", modelName, err)
	}

	// target is the transition's record; side is written by the effect before
	// the later write fails. A failed transition must leave both untouched.
	var targetID, sideID int64
	if err := pool.QueryRow(ctx,
		fmt.Sprintf("INSERT INTO %s (name, state, write_date) VALUES ($1, 'draft', now()) RETURNING id", table),
		"target").Scan(&targetID); err != nil {
		t.Fatalf("failed to insert the target record: %v", err)
	}
	if err := pool.QueryRow(ctx,
		fmt.Sprintf("INSERT INTO %s (name, state, write_date) VALUES ($1, 'draft', now()) RETURNING id", table),
		"side").Scan(&sideID); err != nil {
		t.Fatalf("failed to insert the side record: %v", err)
	}

	// Configure the workflow the way an operator would, then load it through
	// the engine instead of hand-building the struct.
	var wfID, draftID, confirmedID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_workflow (name, model, state_field, active)
		VALUES ('Earlier Effect WF', $1, 'state', true) RETURNING id
	`, modelName).Scan(&wfID); err != nil {
		t.Fatalf("failed to create the workflow: %v", err)
	}
	defer func() {
		pool.Exec(ctx, "DELETE FROM ir_workflow_history WHERE workflow_id = $1", wfID)
		pool.Exec(ctx, "DELETE FROM ir_workflow_transition WHERE workflow_id = $1", wfID)
		pool.Exec(ctx, "DELETE FROM ir_workflow_state WHERE workflow_id = $1", wfID)
		pool.Exec(ctx, "DELETE FROM ir_workflow WHERE id = $1", wfID)
	}()
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_workflow_state (workflow_id, name, label, sequence, is_start, is_terminal, fold)
		VALUES ($1, 'draft', 'Draft', 10, true, false, false) RETURNING id
	`, wfID).Scan(&draftID); err != nil {
		t.Fatalf("failed to create the draft state: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_workflow_state (workflow_id, name, label, sequence, is_start, is_terminal, fold)
		VALUES ($1, 'confirmed', 'Confirmed', 20, false, false, false) RETURNING id
	`, wfID).Scan(&confirmedID); err != nil {
		t.Fatalf("failed to create the confirmed state: %v", err)
	}

	// The effect writes the side record, then performs a write the field's
	// options reject, which fails the whole transition.
	method := fmt.Sprintf("action_write_side_then_fail_%d", time.Now().UnixNano())
	registry.GetMethodRegistry().Register(modelName, method, func(callCtx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		envObj, ok := env.FromContext(callCtx)
		if !ok || envObj == nil {
			return nil, fmt.Errorf("workflow effect has no ORM environment")
		}
		effectPool, ok := envObj.DB().(*db.Pool)
		if !ok || effectPool == nil {
			return nil, fmt.Errorf("workflow effect environment has no database pool")
		}
		if err := operations.Write(callCtx, effectPool, reg, nil, nil, modelName, table,
			[]int64{sideID}, map[string]interface{}{"name": "EARLIER-EFFECT"}); err != nil {
			return nil, err
		}
		if err := operations.Write(callCtx, effectPool, reg, nil, nil, modelName, table,
			[]int64{sideID}, map[string]interface{}{"state": "archived"}); err != nil {
			return nil, err
		}
		return nil, nil
	})

	if _, err := pool.Exec(ctx, `
		INSERT INTO ir_workflow_transition (workflow_id, name, from_state_id, to_state_id, action_type, action_data, sequence, active)
		VALUES ($1, 'Confirm', $2, $3, 'call_method', $4, 10, true)
	`, wfID, draftID, confirmedID, method); err != nil {
		t.Fatalf("failed to create the transition: %v", err)
	}

	type record struct {
		name, state string
		writeDate   string
	}
	readRecord := func(id int64) record {
		var r record
		if err := pool.QueryRow(ctx,
			fmt.Sprintf("SELECT name, state, write_date::text FROM %s WHERE id = $1", table), id,
		).Scan(&r.name, &r.state, &r.writeDate); err != nil {
			t.Fatalf("failed to read %s(%d): %v", table, id, err)
		}
		return r
	}
	beforeTarget, beforeSide := readRecord(targetID), readRecord(sideID)

	engine := NewEngineWithRegistry(pool, reg)
	wf, err := engine.GetWorkflow(ctx, modelName)
	if err != nil {
		t.Fatalf("GetWorkflow(%s) error = %v", modelName, err)
	}

	// The request environment a server middleware installs, bound to the root
	// pool. ExecuteTransition must rebind it to its own transaction.
	callCtx := env.WithEnv(ctx, env.New(ctx, pool, 0))
	if err := engine.ExecuteTransition(callCtx, wf, targetID, "draft", "confirmed", "effect must fail"); err == nil {
		t.Fatal("ExecuteTransition returned nil although the transition effect was designed to fail")
	}

	afterTarget, afterSide := readRecord(targetID), readRecord(sideID)
	if afterTarget != beforeTarget {
		t.Errorf("target record changed after a failed effect: before=%+v after=%+v; the state write was not rolled back",
			beforeTarget, afterTarget)
	}
	if afterSide != beforeSide {
		t.Errorf("earlier effect survived a failed transition: before=%+v after=%+v; the transition committed partially",
			beforeSide, afterSide)
	}

	var historyCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ir_workflow_history WHERE model = $1 AND record_id = $2`,
		modelName, targetID).Scan(&historyCount); err != nil {
		t.Fatalf("failed to count history rows: %v", err)
	}
	if historyCount != 0 {
		t.Errorf("history has %d rows after a failed effect, want 0; the transition was recorded despite failing", historyCount)
	}
}

// workflowMailSchema mirrors the mail module's tables (migrations 000001 and
// 000002) and res_users.partner_id. The hand-written shared test schema
// predates the mail module, so the send_email tests build what they need with
// CREATE TABLE IF NOT EXISTS, like the internal/models mail tests do.
const workflowMailSchema = `
ALTER TABLE res_users ADD COLUMN IF NOT EXISTS partner_id INTEGER;

CREATE TABLE IF NOT EXISTS mail_message_subtype (
	id SERIAL PRIMARY KEY,
	name VARCHAR(255) NOT NULL,
	description TEXT,
	internal BOOLEAN DEFAULT false,
	"default" BOOLEAN DEFAULT false,
	sequence INTEGER DEFAULT 10,
	create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS mail_message (
	id SERIAL PRIMARY KEY,
	model VARCHAR(255),
	res_id INTEGER,
	body TEXT,
	message_type VARCHAR(50) NOT NULL,
	subtype_id INTEGER REFERENCES mail_message_subtype(id) ON DELETE SET NULL,
	author_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
	date TIMESTAMP WITH TIME ZONE,
	record_name VARCHAR(255),
	create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS mail_followers (
	id SERIAL PRIMARY KEY,
	res_model VARCHAR(255) NOT NULL,
	res_id INTEGER,
	partner_id INTEGER NOT NULL REFERENCES res_partner(id) ON DELETE CASCADE,
	create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS mail_followers_mail_message_subtype_rel (
	mail_followers_id INTEGER NOT NULL REFERENCES mail_followers(id) ON DELETE CASCADE,
	mail_message_subtype_id INTEGER NOT NULL REFERENCES mail_message_subtype(id) ON DELETE CASCADE,
	PRIMARY KEY (mail_followers_id, mail_message_subtype_id)
);
`

func ensureWorkflowMailSchema(t *testing.T, pool *db.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), workflowMailSchema); err != nil {
		t.Fatalf("failed to ensure the mail test schema: %v", err)
	}
}

// ensureWorkflowMailSubtype returns the subtype id for an ir_model_data xmlid,
// seeding the subtype and xmlid if absent and deleting the rows it created.
func ensureWorkflowMailSubtype(t *testing.T, pool *db.Pool, module, name, subtypeName string, internal, isDefault bool, sequence int) int64 {
	t.Helper()
	ctx := context.Background()

	var subtypeID int64
	err := pool.QueryRow(ctx,
		`SELECT res_id FROM ir_model_data WHERE module = $1 AND name = $2`, module, name).Scan(&subtypeID)
	if err == nil {
		return subtypeID
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO mail_message_subtype (name, internal, "default", sequence) VALUES ($1, $2, $3, $4) RETURNING id`,
		subtypeName, internal, isDefault, sequence).Scan(&subtypeID); err != nil {
		t.Fatalf("failed to seed subtype %s: %v", subtypeName, err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ir_model_data (module, name, model, res_id) VALUES ($1, $2, 'mail.message.subtype', $3)`,
		module, name, subtypeID); err != nil {
		t.Fatalf("failed to seed subtype xmlid %s.%s: %v", module, name, err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM ir_model_data WHERE module = $1 AND name = $2`, module, name)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_message_subtype WHERE id = $1`, subtypeID)
	})
	return subtypeID
}

// setupSendEmailTransition prepares everything a send_email transition needs on
// a real res_partner: the mail schema, the message_post method (through the
// production registration path), a res.partner row, an acting user with a
// partner, and an ir_workflow row so the history insert's foreign key holds.
// The action body is the argument. It returns the ids and a cleanup that
// removes every row it created.
func setupSendEmailTransition(t *testing.T, pool *db.Pool, actionData string) (partnerID, uid, authorPartnerID, wfID int64, wf *Workflow, callCtx context.Context) {
	t.Helper()
	ctx := context.Background()

	ensureWorkflowMailSchema(t, pool)
	testutil.RegisterTestModels(t, registry.GetRegistry())
	if err := models.RegisterMethods(pool, registry.GetRegistry()); err != nil {
		t.Fatalf("models.RegisterMethods() error = %v", err)
	}

	uid = testutil.GetTestUserID(ctx, pool, t)
	authorPartnerID = testutil.GetTestPartnerID(ctx, pool, t)
	var previousPartner sql.NullInt64
	if err := pool.QueryRow(ctx, `SELECT partner_id FROM res_users WHERE id = $1`, uid).Scan(&previousPartner); err != nil {
		t.Fatalf("failed to read the acting user's partner: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE res_users SET partner_id = $1 WHERE id = $2`, authorPartnerID, uid); err != nil {
		t.Fatalf("failed to link the acting user to a partner: %v", err)
	}

	if err := pool.QueryRow(ctx,
		`INSERT INTO res_partner (name, type) VALUES ($1, 'contact') RETURNING id`,
		fmt.Sprintf("ZQ7 wf send_email %d", time.Now().UnixNano())).Scan(&partnerID); err != nil {
		t.Fatalf("failed to create the transitioned partner: %v", err)
	}

	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_workflow (name, model, state_field, active)
		VALUES ($1, 'res.partner', 'type', true) RETURNING id`,
		fmt.Sprintf("Send Email WF %d", time.Now().UnixNano())).Scan(&wfID); err != nil {
		t.Fatalf("failed to create the workflow row: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_message WHERE model = 'res.partner' AND res_id = $1`, partnerID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_followers WHERE res_model = 'res.partner' AND res_id = $1`, partnerID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM ir_workflow_history WHERE model = 'res.partner' AND record_id = $1`, partnerID)
		// Give the shared test user its previous partner back (every user has
		// one since MAIL-001d), not NULL.
		var restore interface{}
		if previousPartner.Valid {
			restore = previousPartner.Int64
		}
		_, _ = pool.Exec(cleanupCtx, `UPDATE res_users SET partner_id = $1 WHERE id = $2`, restore, uid)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM res_partner WHERE id = $1`, partnerID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM ir_workflow WHERE id = $1`, wfID)
	})

	wf = &Workflow{
		ID:         wfID,
		Name:       "Send Email WF",
		Model:      "res.partner",
		StateField: "type",
		States: []State{
			{ID: 1, Name: "contact", Label: "Contact"},
			{ID: 2, Name: "invoice", Label: "Invoice Address"},
		},
		Transitions: []Transition{
			{
				FromState:  "contact",
				ToState:    "invoice",
				Name:       "Notify",
				ActionType: "send_email",
				ActionData: actionData,
				Active:     true,
			},
		},
	}

	// The request environment a server middleware installs, carrying the acting
	// user so message_post stamps that user's partner as the author.
	callCtx = env.WithEnv(ctx, env.New(ctx, pool, uid))
	return partnerID, uid, authorPartnerID, wfID, wf, callCtx
}

// A send_email transition on a res.partner posts exactly one mail.message
// through the registered message_post: the transition's body, message_type
// 'notification', the mail.mt_note subtype, and the acting user's partner as
// author. Nothing is sent by e-mail.
func TestIntegration_SendEmailTransitionPostsMessage(t *testing.T) {
	// Not parallel: it shares the one test database and seeds a unique active
	// ir_workflow row on res.partner.
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	const body = "ZQ7 workflow notification body"
	subtypeID := ensureWorkflowMailSubtype(t, pool, "mail", "mt_note", "Note", true, false, 20)
	partnerID, _, authorPartnerID, _, wf, callCtx := setupSendEmailTransition(t, pool, fmt.Sprintf(`{"body": %q}`, body))

	engine := NewEngine(pool)
	if err := engine.ExecuteTransition(callCtx, wf, partnerID, "contact", "invoice", "notify the record"); err != nil {
		t.Fatalf("ExecuteTransition() error = %v", err)
	}

	var partnerType string
	if err := pool.QueryRow(ctx, `SELECT type FROM res_partner WHERE id = $1`, partnerID).Scan(&partnerType); err != nil {
		t.Fatalf("failed to read the partner back: %v", err)
	}
	if partnerType != "invoice" {
		t.Errorf("partner type = %q after the transition, want %q", partnerType, "invoice")
	}

	var count int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM mail_message WHERE model = 'res.partner' AND res_id = $1`, partnerID).Scan(&count); err != nil {
		t.Fatalf("failed to count messages: %v", err)
	}
	if count != 1 {
		t.Fatalf("mail_message count = %d, want exactly 1", count)
	}

	var storedBody, messageType string
	var storedSubtype, storedAuthor int64
	if err := pool.QueryRow(ctx, `
		SELECT body, message_type, COALESCE(subtype_id, 0), COALESCE(author_id, 0)
		  FROM mail_message WHERE model = 'res.partner' AND res_id = $1`, partnerID,
	).Scan(&storedBody, &messageType, &storedSubtype, &storedAuthor); err != nil {
		t.Fatalf("failed to read the posted message: %v", err)
	}
	if want := "<p>" + body + "</p>"; storedBody != want {
		t.Errorf("message body = %q, want %q", storedBody, want)
	}
	if messageType != "notification" {
		t.Errorf("message_type = %q, want %q", messageType, "notification")
	}
	if storedSubtype != subtypeID {
		t.Errorf("subtype_id = %d, want %d (mail.mt_note)", storedSubtype, subtypeID)
	}
	if storedAuthor != authorPartnerID {
		t.Errorf("author_id = %d, want the acting user's partner %d", storedAuthor, authorPartnerID)
	}

	var historyCount int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM ir_workflow_history WHERE model = 'res.partner' AND record_id = $1`, partnerID).Scan(&historyCount); err != nil {
		t.Fatalf("failed to count history rows: %v", err)
	}
	if historyCount != 1 {
		t.Errorf("history count = %d, want 1", historyCount)
	}
}

// A send_email transition whose post fails must leave no message, no state
// change and no history row: the state write, the effect and the history insert
// are one transaction. The body here carries a NUL byte, which message_post's
// INSERT into mail_message cannot store, so the real method returns an error
// after the state write has already happened inside the transaction.
func TestIntegration_SendEmailTransitionRollsBackWhenPostFails(t *testing.T) {
	// Not parallel: it shares the one test database and seeds a unique active
	// ir_workflow row on res.partner.
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	partnerID, _, _, _, wf, callCtx := setupSendEmailTransition(t, pool, `{"body": "\u0000"}`)

	engine := NewEngine(pool)
	if err := engine.ExecuteTransition(callCtx, wf, partnerID, "contact", "invoice", "post must fail"); err == nil {
		t.Fatal("ExecuteTransition() returned nil although the message_post insert was designed to fail")
	}

	var partnerType string
	if err := pool.QueryRow(ctx, `SELECT type FROM res_partner WHERE id = $1`, partnerID).Scan(&partnerType); err != nil {
		t.Fatalf("failed to read the partner back: %v", err)
	}
	if partnerType != "contact" {
		t.Errorf("partner type = %q after a failed post, want %q; the state write was not rolled back", partnerType, "contact")
	}

	var messageCount int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM mail_message WHERE model = 'res.partner' AND res_id = $1`, partnerID).Scan(&messageCount); err != nil {
		t.Fatalf("failed to count messages: %v", err)
	}
	if messageCount != 0 {
		t.Errorf("mail_message count = %d after a failed post, want 0; the message survived the rollback", messageCount)
	}

	var historyCount int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM ir_workflow_history WHERE model = 'res.partner' AND record_id = $1`, partnerID).Scan(&historyCount); err != nil {
		t.Fatalf("failed to count history rows: %v", err)
	}
	if historyCount != 0 {
		t.Errorf("history count = %d after a failed post, want 0", historyCount)
	}
}
