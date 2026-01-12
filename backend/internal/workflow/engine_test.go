package workflow

import (
	"context"
	"testing"

	dom "godo/internal/orm/domain"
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
		Name:        "draft",
		Description: "Draft state",
	}

	if state.Name != "draft" {
		t.Errorf("Expected name 'draft', got '%s'", state.Name)
	}
	if state.Description != "Draft state" {
		t.Errorf("Expected description 'Draft state', got '%s'", state.Description)
	}
}

func TestTransition(t *testing.T) {
	transition := Transition{
		From:      "draft",
		To:        "confirmed",
		Condition: dom.Domain{},
		Action:    "send_notification",
	}

	if transition.From != "draft" {
		t.Errorf("Expected From 'draft', got '%s'", transition.From)
	}
	if transition.To != "confirmed" {
		t.Errorf("Expected To 'confirmed', got '%s'", transition.To)
	}
	if transition.Action != "send_notification" {
		t.Errorf("Expected Action 'send_notification', got '%s'", transition.Action)
	}
}

func TestWorkflow(t *testing.T) {
	workflow := Workflow{
		Model: "sale.order",
		States: []State{
			{Name: "draft", Description: "Draft"},
			{Name: "confirmed", Description: "Confirmed"},
			{Name: "done", Description: "Done"},
		},
		Transitions: []Transition{
			{From: "draft", To: "confirmed", Action: "confirm_order"},
			{From: "confirmed", To: "done", Action: "complete_order"},
		},
	}

	if workflow.Model != "sale.order" {
		t.Errorf("Expected model 'sale.order', got '%s'", workflow.Model)
	}
	if len(workflow.States) != 3 {
		t.Errorf("Expected 3 states, got %d", len(workflow.States))
	}
	if len(workflow.Transitions) != 2 {
		t.Errorf("Expected 2 transitions, got %d", len(workflow.Transitions))
	}
}

func TestExecuteTransition_ValidTransition(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		Model: "sale.order",
		States: []State{
			{Name: "draft", Description: "Draft"},
			{Name: "confirmed", Description: "Confirmed"},
		},
		Transitions: []Transition{
			{From: "draft", To: "confirmed", Action: "confirm_order"},
		},
	}

	err := engine.ExecuteTransition(ctx, workflow, 1, "draft", "confirmed")
	if err != nil {
		t.Errorf("Expected no error for valid transition, got: %v", err)
	}
}

func TestExecuteTransition_InvalidTransition(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		Model: "sale.order",
		States: []State{
			{Name: "draft", Description: "Draft"},
			{Name: "confirmed", Description: "Confirmed"},
		},
		Transitions: []Transition{
			{From: "draft", To: "confirmed", Action: "confirm_order"},
		},
	}

	// Try invalid transition (confirmed -> draft doesn't exist)
	err := engine.ExecuteTransition(ctx, workflow, 1, "confirmed", "draft")
	if err == nil {
		t.Error("Expected error for invalid transition, got nil")
	}
	expectedMsg := "no transition from confirmed to draft"
	if err.Error() != expectedMsg {
		t.Errorf("Expected error message '%s', got '%s'", expectedMsg, err.Error())
	}
}

func TestExecuteTransition_NonExistentFromState(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		Model: "sale.order",
		States: []State{
			{Name: "draft", Description: "Draft"},
		},
		Transitions: []Transition{
			{From: "draft", To: "confirmed", Action: "confirm_order"},
		},
	}

	// Try transition from non-existent state
	err := engine.ExecuteTransition(ctx, workflow, 1, "unknown", "confirmed")
	if err == nil {
		t.Error("Expected error for non-existent from state")
	}
}

func TestGetAvailableTransitions_WithTransitions(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		Model: "sale.order",
		States: []State{
			{Name: "draft", Description: "Draft"},
			{Name: "confirmed", Description: "Confirmed"},
			{Name: "cancelled", Description: "Cancelled"},
			{Name: "done", Description: "Done"},
		},
		Transitions: []Transition{
			{From: "draft", To: "confirmed", Action: "confirm_order"},
			{From: "draft", To: "cancelled", Action: "cancel_order"},
			{From: "confirmed", To: "done", Action: "complete_order"},
			{From: "confirmed", To: "cancelled", Action: "cancel_order"},
		},
	}

	// From draft, should have 2 available transitions
	available := engine.GetAvailableTransitions(ctx, workflow, "draft")
	if len(available) != 2 {
		t.Errorf("Expected 2 available transitions from draft, got %d", len(available))
	}

	// Verify the transitions are correct
	foundConfirmed := false
	foundCancelled := false
	for _, tr := range available {
		if tr.To == "confirmed" {
			foundConfirmed = true
		}
		if tr.To == "cancelled" {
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

func TestGetAvailableTransitions_NoTransitions(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		Model: "sale.order",
		States: []State{
			{Name: "draft", Description: "Draft"},
			{Name: "done", Description: "Done"},
		},
		Transitions: []Transition{
			{From: "draft", To: "done", Action: "complete"},
		},
	}

	// From done, should have 0 available transitions (terminal state)
	available := engine.GetAvailableTransitions(ctx, workflow, "done")
	if len(available) != 0 {
		t.Errorf("Expected 0 available transitions from done (terminal state), got %d", len(available))
	}
}

func TestGetAvailableTransitions_UnknownState(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		Model: "sale.order",
		States: []State{
			{Name: "draft", Description: "Draft"},
		},
		Transitions: []Transition{
			{From: "draft", To: "confirmed", Action: "confirm"},
		},
	}

	// From unknown state, should have 0 available transitions
	available := engine.GetAvailableTransitions(ctx, workflow, "unknown")
	if len(available) != 0 {
		t.Errorf("Expected 0 available transitions from unknown state, got %d", len(available))
	}
}

func TestExecuteTransition_WithAction(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		Model: "sale.order",
		States: []State{
			{Name: "draft", Description: "Draft"},
			{Name: "confirmed", Description: "Confirmed"},
		},
		Transitions: []Transition{
			{From: "draft", To: "confirmed", Action: "send_confirmation_email"},
		},
	}

	// Execute transition with action - should not error even though action execution is stub
	err := engine.ExecuteTransition(ctx, workflow, 1, "draft", "confirmed")
	if err != nil {
		t.Errorf("Expected no error when executing transition with action, got: %v", err)
	}
}

func TestExecuteTransition_WithCondition(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	// Create a workflow with a condition (domain)
	workflow := &Workflow{
		Model: "sale.order",
		States: []State{
			{Name: "draft", Description: "Draft"},
			{Name: "confirmed", Description: "Confirmed"},
		},
		Transitions: []Transition{
			{
				From:      "draft",
				To:        "confirmed",
				Condition: dom.Domain{[]interface{}{"amount_total", ">", 0}},
				Action:    "confirm",
			},
		},
	}

	// Execute transition with condition - currently condition evaluation is not implemented
	// but it should not error
	err := engine.ExecuteTransition(ctx, workflow, 1, "draft", "confirmed")
	if err != nil {
		t.Errorf("Expected no error when executing transition with condition, got: %v", err)
	}
}

func TestWorkflow_EmptyStates(t *testing.T) {
	workflow := Workflow{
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

func TestMultipleTransitionsFromSameState(t *testing.T) {
	engine := NewEngine(nil)
	ctx := context.Background()

	workflow := &Workflow{
		Model: "project.task",
		States: []State{
			{Name: "new", Description: "New"},
			{Name: "in_progress", Description: "In Progress"},
			{Name: "on_hold", Description: "On Hold"},
			{Name: "done", Description: "Done"},
			{Name: "cancelled", Description: "Cancelled"},
		},
		Transitions: []Transition{
			{From: "new", To: "in_progress", Action: "start"},
			{From: "new", To: "cancelled", Action: "cancel"},
			{From: "in_progress", To: "on_hold", Action: "pause"},
			{From: "in_progress", To: "done", Action: "complete"},
			{From: "in_progress", To: "cancelled", Action: "cancel"},
			{From: "on_hold", To: "in_progress", Action: "resume"},
		},
	}

	// Test from new
	availableFromNew := engine.GetAvailableTransitions(ctx, workflow, "new")
	if len(availableFromNew) != 2 {
		t.Errorf("Expected 2 transitions from 'new', got %d", len(availableFromNew))
	}

	// Test from in_progress
	availableFromInProgress := engine.GetAvailableTransitions(ctx, workflow, "in_progress")
	if len(availableFromInProgress) != 3 {
		t.Errorf("Expected 3 transitions from 'in_progress', got %d", len(availableFromInProgress))
	}

	// Test from on_hold
	availableFromOnHold := engine.GetAvailableTransitions(ctx, workflow, "on_hold")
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
		err := engine.ExecuteTransition(ctx, workflow, 1, tc.from, tc.to)
		if err != nil {
			t.Errorf("Expected valid transition from '%s' to '%s', got error: %v", tc.from, tc.to, err)
		}
	}
}
