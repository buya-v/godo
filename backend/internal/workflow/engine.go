package workflow

import (
	"context"
	"fmt"
	"godo/internal/db"
	dom "godo/internal/orm/domain"
)

// State represents a workflow state
type State struct {
	Name        string
	Description string
}

// Transition represents a state transition
type Transition struct {
	From      string
	To        string
	Condition dom.Domain // Domain-based guard condition
	Action    string     // Action to execute on transition
}

// Workflow represents a workflow definition
type Workflow struct {
	Model       string
	States      []State
	Transitions []Transition
}

// Engine executes workflow transitions
type Engine struct {
	dbPool *db.Pool
}

// NewEngine creates a new workflow engine
func NewEngine(dbPool *db.Pool) *Engine {
	return &Engine{dbPool: dbPool}
}

// ExecuteTransition executes a state transition
func (e *Engine) ExecuteTransition(ctx context.Context, workflow *Workflow, recordID int64, fromState, toState string) error {
	// Find transition
	var transition *Transition
	for _, t := range workflow.Transitions {
		if t.From == fromState && t.To == toState {
			transition = &t
			break
		}
	}

	if transition == nil {
		return fmt.Errorf("no transition from %s to %s", fromState, toState)
	}

	// Check condition (domain-based guard)
	// In production, evaluate the domain against the record
	// For now, simplified implementation

	// Execute action
	if transition.Action != "" {
		// Execute the action (e.g., send notification, update fields)
		// Simplified for now
	}

	return nil
}

// GetAvailableTransitions returns available transitions from current state
func (e *Engine) GetAvailableTransitions(ctx context.Context, workflow *Workflow, currentState string) []Transition {
	var available []Transition
	for _, t := range workflow.Transitions {
		if t.From == currentState {
			available = append(available, t)
		}
	}
	return available
}
