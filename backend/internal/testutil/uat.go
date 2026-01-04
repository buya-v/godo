package testutil

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// UATSuite represents a User Acceptance Test suite
type UATSuite struct {
	*TestSuite
	Scenarios   []*Scenario
	CurrentStep *Step
	Results     *UATResults
}

// Scenario represents a test scenario (user story)
type Scenario struct {
	Name        string
	Description string
	Tags        []string
	Steps       []*Step
	Passed      bool
	Error       error
	Duration    time.Duration
}

// Step represents a test step (Given/When/Then)
type Step struct {
	Type        StepType
	Description string
	Action      func(ctx context.Context) error
	Passed      bool
	Error       error
	Duration    time.Duration
}

// StepType represents the type of step
type StepType string

const (
	StepGiven StepType = "Given"
	StepWhen  StepType = "When"
	StepThen  StepType = "Then"
	StepAnd   StepType = "And"
	StepBut   StepType = "But"
)

// UATResults holds UAT execution results
type UATResults struct {
	TotalScenarios  int
	PassedScenarios int
	FailedScenarios int
	TotalSteps      int
	PassedSteps     int
	FailedSteps     int
	Duration        time.Duration
	Failures        []string
}

// NewUATSuite creates a new UAT test suite
func NewUATSuite(t *testing.T) *UATSuite {
	ts := NewTestSuite(t, DefaultTestSuiteConfig())

	// Register test models
	RegisterTestModels(t, ts.Registry)

	return &UATSuite{
		TestSuite: ts,
		Scenarios: make([]*Scenario, 0),
		Results:   &UATResults{},
	}
}

// Feature starts a new feature description (for documentation)
func (us *UATSuite) Feature(name, description string) *UATSuite {
	us.T.Logf("Feature: %s", name)
	us.T.Logf("  %s", description)
	return us
}

// Scenario creates a new test scenario
func (us *UATSuite) Scenario(name string) *Scenario {
	scenario := &Scenario{
		Name:   name,
		Steps:  make([]*Step, 0),
		Passed: true,
	}
	us.Scenarios = append(us.Scenarios, scenario)
	return scenario
}

// WithDescription adds a description to the scenario
func (s *Scenario) WithDescription(desc string) *Scenario {
	s.Description = desc
	return s
}

// WithTags adds tags to the scenario for filtering
func (s *Scenario) WithTags(tags ...string) *Scenario {
	s.Tags = append(s.Tags, tags...)
	return s
}

// Given adds a Given step
func (s *Scenario) Given(description string, action func(ctx context.Context) error) *Scenario {
	s.Steps = append(s.Steps, &Step{
		Type:        StepGiven,
		Description: description,
		Action:      action,
	})
	return s
}

// When adds a When step
func (s *Scenario) When(description string, action func(ctx context.Context) error) *Scenario {
	s.Steps = append(s.Steps, &Step{
		Type:        StepWhen,
		Description: description,
		Action:      action,
	})
	return s
}

// Then adds a Then step
func (s *Scenario) Then(description string, action func(ctx context.Context) error) *Scenario {
	s.Steps = append(s.Steps, &Step{
		Type:        StepThen,
		Description: description,
		Action:      action,
	})
	return s
}

// And adds an And step
func (s *Scenario) And(description string, action func(ctx context.Context) error) *Scenario {
	s.Steps = append(s.Steps, &Step{
		Type:        StepAnd,
		Description: description,
		Action:      action,
	})
	return s
}

// But adds a But step
func (s *Scenario) But(description string, action func(ctx context.Context) error) *Scenario {
	s.Steps = append(s.Steps, &Step{
		Type:        StepBut,
		Description: description,
		Action:      action,
	})
	return s
}

// Run executes all scenarios in the UAT suite
func (us *UATSuite) Run() *UATResults {
	startTime := time.Now()
	ctx := context.Background()

	for _, scenario := range us.Scenarios {
		us.runScenario(ctx, scenario)
	}

	us.Results.Duration = time.Since(startTime)
	us.printResults()

	return us.Results
}

// RunWithTags runs only scenarios with matching tags
func (us *UATSuite) RunWithTags(tags ...string) *UATResults {
	startTime := time.Now()
	ctx := context.Background()

	for _, scenario := range us.Scenarios {
		if hasAnyTag(scenario.Tags, tags) {
			us.runScenario(ctx, scenario)
		}
	}

	us.Results.Duration = time.Since(startTime)
	us.printResults()

	return us.Results
}

func hasAnyTag(scenarioTags, filterTags []string) bool {
	for _, ft := range filterTags {
		for _, st := range scenarioTags {
			if strings.EqualFold(ft, st) {
				return true
			}
		}
	}
	return false
}

func (us *UATSuite) runScenario(ctx context.Context, scenario *Scenario) {
	us.T.Logf("\n  Scenario: %s", scenario.Name)
	if scenario.Description != "" {
		us.T.Logf("    %s", scenario.Description)
	}

	scenarioStart := time.Now()
	us.Results.TotalScenarios++

	for _, step := range scenario.Steps {
		us.Results.TotalSteps++
		stepStart := time.Now()

		us.T.Logf("    %s %s", step.Type, step.Description)

		if err := step.Action(ctx); err != nil {
			step.Passed = false
			step.Error = err
			step.Duration = time.Since(stepStart)
			scenario.Passed = false
			scenario.Error = err

			us.T.Logf("      ✗ FAILED: %v", err)
			us.Results.FailedSteps++
			us.Results.Failures = append(us.Results.Failures,
				fmt.Sprintf("Scenario: %s, Step: %s %s, Error: %v",
					scenario.Name, step.Type, step.Description, err))

			// Stop executing remaining steps in this scenario
			break
		}

		step.Passed = true
		step.Duration = time.Since(stepStart)
		us.Results.PassedSteps++
		us.T.Logf("      ✓ passed (%.2fms)", float64(step.Duration.Microseconds())/1000)
	}

	scenario.Duration = time.Since(scenarioStart)

	if scenario.Passed {
		us.Results.PassedScenarios++
		us.T.Logf("  ✓ Scenario PASSED (%.2fms)\n", float64(scenario.Duration.Microseconds())/1000)
	} else {
		us.Results.FailedScenarios++
		us.T.Logf("  ✗ Scenario FAILED (%.2fms)\n", float64(scenario.Duration.Microseconds())/1000)
	}
}

func (us *UATSuite) printResults() {
	us.T.Log("\n========================================")
	us.T.Log("UAT Results Summary")
	us.T.Log("========================================")
	us.T.Logf("Scenarios: %d passed, %d failed, %d total",
		us.Results.PassedScenarios, us.Results.FailedScenarios, us.Results.TotalScenarios)
	us.T.Logf("Steps: %d passed, %d failed, %d total",
		us.Results.PassedSteps, us.Results.FailedSteps, us.Results.TotalSteps)
	us.T.Logf("Duration: %.2fs", us.Results.Duration.Seconds())

	if len(us.Results.Failures) > 0 {
		us.T.Log("\nFailures:")
		for i, failure := range us.Results.Failures {
			us.T.Logf("  %d. %s", i+1, failure)
		}
	}

	us.T.Log("========================================\n")
}

// AssertAllPassed fails the test if any scenarios failed
func (us *UATSuite) AssertAllPassed() {
	if us.Results.FailedScenarios > 0 {
		us.T.Fatalf("%d scenarios failed", us.Results.FailedScenarios)
	}
}

// UATContext provides context data for steps
type UATContext struct {
	Data map[string]interface{}
}

// NewUATContext creates a new UAT context for sharing data between steps
func NewUATContext() *UATContext {
	return &UATContext{
		Data: make(map[string]interface{}),
	}
}

// Set stores a value in the context
func (uc *UATContext) Set(key string, value interface{}) {
	uc.Data[key] = value
}

// Get retrieves a value from the context
func (uc *UATContext) Get(key string) interface{} {
	return uc.Data[key]
}

// GetInt retrieves an int value
func (uc *UATContext) GetInt(key string) int64 {
	v := uc.Data[key]
	switch val := v.(type) {
	case int:
		return int64(val)
	case int64:
		return val
	case float64:
		return int64(val)
	}
	return 0
}

// GetString retrieves a string value
func (uc *UATContext) GetString(key string) string {
	if v, ok := uc.Data[key].(string); ok {
		return v
	}
	return ""
}

// GetBool retrieves a bool value
func (uc *UATContext) GetBool(key string) bool {
	if v, ok := uc.Data[key].(bool); ok {
		return v
	}
	return false
}

// Clear clears all context data
func (uc *UATContext) Clear() {
	uc.Data = make(map[string]interface{})
}

// CreateUATScenario is a helper to create common UAT scenarios
type UATScenarioBuilder struct {
	suite    *UATSuite
	scenario *Scenario
	context  *UATContext
}

// NewUATScenarioBuilder creates a new scenario builder
func (us *UATSuite) NewScenarioBuilder(name string) *UATScenarioBuilder {
	return &UATScenarioBuilder{
		suite:    us,
		scenario: us.Scenario(name),
		context:  NewUATContext(),
	}
}

// Description adds a description
func (b *UATScenarioBuilder) Description(desc string) *UATScenarioBuilder {
	b.scenario.WithDescription(desc)
	return b
}

// Tags adds tags
func (b *UATScenarioBuilder) Tags(tags ...string) *UATScenarioBuilder {
	b.scenario.WithTags(tags...)
	return b
}

// Given adds a Given step with access to context
func (b *UATScenarioBuilder) Given(description string, action func(ctx context.Context, uc *UATContext) error) *UATScenarioBuilder {
	uc := b.context
	b.scenario.Given(description, func(ctx context.Context) error {
		return action(ctx, uc)
	})
	return b
}

// When adds a When step with access to context
func (b *UATScenarioBuilder) When(description string, action func(ctx context.Context, uc *UATContext) error) *UATScenarioBuilder {
	uc := b.context
	b.scenario.When(description, func(ctx context.Context) error {
		return action(ctx, uc)
	})
	return b
}

// Then adds a Then step with access to context
func (b *UATScenarioBuilder) Then(description string, action func(ctx context.Context, uc *UATContext) error) *UATScenarioBuilder {
	uc := b.context
	b.scenario.Then(description, func(ctx context.Context) error {
		return action(ctx, uc)
	})
	return b
}

// And adds an And step with access to context
func (b *UATScenarioBuilder) And(description string, action func(ctx context.Context, uc *UATContext) error) *UATScenarioBuilder {
	uc := b.context
	b.scenario.And(description, func(ctx context.Context) error {
		return action(ctx, uc)
	})
	return b
}

// Build returns the built scenario
func (b *UATScenarioBuilder) Build() *Scenario {
	return b.scenario
}
