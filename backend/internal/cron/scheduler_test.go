package cron

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

func TestCalculateNextCall(t *testing.T) {
	t.Parallel()
	s := &Scheduler{}
	from := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		intervalType   string
		intervalNumber int
		expected       time.Time
	}{
		{
			"minutes",
			"minutes", 30,
			from.Add(30 * time.Minute),
		},
		{
			"hours",
			"hours", 2,
			from.Add(2 * time.Hour),
		},
		{
			"days",
			"days", 3,
			time.Date(2026, 1, 18, 10, 0, 0, 0, time.UTC),
		},
		{
			"weeks",
			"weeks", 1,
			time.Date(2026, 1, 22, 10, 0, 0, 0, time.UTC),
		},
		{
			"months",
			"months", 2,
			time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC),
		},
		{
			"default (unknown type defaults to daily)",
			"unknown", 1,
			time.Date(2026, 1, 16, 10, 0, 0, 0, time.UTC),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := &CronJob{
				IntervalType:   tt.intervalType,
				IntervalNumber: tt.intervalNumber,
			}
			result := s.calculateNextCall(job, from)
			if !result.Equal(tt.expected) {
				t.Errorf("calculateNextCall(%s, %d) = %v, want %v",
					tt.intervalType, tt.intervalNumber, result, tt.expected)
			}
		})
	}
}

func TestNewScheduler(t *testing.T) {
	t.Parallel()
	s := NewScheduler(nil)
	if s == nil {
		t.Fatal("NewScheduler should return non-nil")
	}
	if s.checkInterval != 60*time.Second {
		t.Errorf("checkInterval = %v, want 60s", s.checkInterval)
	}
	if s.jobHandlers == nil {
		t.Error("jobHandlers should be initialized")
	}
	if s.running {
		t.Error("Scheduler should not be running on creation")
	}
}

func TestRegisterHandler(t *testing.T) {
	t.Parallel()
	s := NewScheduler(nil)

	s.RegisterHandler("test.model.method", func(ctx context.Context, job *CronJob) error {
		return nil
	})

	s.mu.Lock()
	_, exists := s.jobHandlers["test.model.method"]
	s.mu.Unlock()

	if !exists {
		t.Error("Handler should be registered")
	}
}

func TestGetSchedulerOrNil(t *testing.T) {
	// Save and restore global
	old := globalScheduler
	defer func() { globalScheduler = old }()

	globalScheduler = nil
	if s := GetSchedulerOrNil(); s != nil {
		t.Error("Expected nil when not initialized")
	}

	globalScheduler = &Scheduler{}
	if s := GetSchedulerOrNil(); s == nil {
		t.Error("Expected non-nil when initialized")
	}
}

func TestIntegration_ListJobs(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	s := NewScheduler(pool)

	// Insert a test job
	jobName := fmt.Sprintf("test_job_%d", time.Now().UnixNano())
	_, err := pool.Exec(ctx, `
		INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, nextcall, active)
		VALUES ($1, 'test.model', 'test_method', 1, 'days', NOW() + INTERVAL '1 day', true)
	`, jobName)
	if err != nil {
		t.Fatalf("Failed to insert test job: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_cron WHERE name = $1", jobName)
	}()

	jobs, err := s.ListJobs(ctx)
	if err != nil {
		t.Fatalf("ListJobs() error = %v", err)
	}
	if len(jobs) < 1 {
		t.Error("Expected at least 1 job")
	}

	found := false
	for _, j := range jobs {
		if j.Name == jobName {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Expected to find job %q in list", jobName)
	}
}

func TestIntegration_TriggerJob(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	s := NewScheduler(pool)

	// Insert a test job with nextcall in the future
	jobName := fmt.Sprintf("test_trigger_%d", time.Now().UnixNano())
	var jobID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, nextcall, active)
		VALUES ($1, 'test.model', 'test_trigger', 1, 'days', NOW() + INTERVAL '1 day', true)
		RETURNING id
	`, jobName).Scan(&jobID)
	if err != nil {
		t.Fatalf("Failed to insert test job: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_cron WHERE id = $1", jobID)
	}()

	// Register a handler so it doesn't warn
	handlerCalled := false
	s.RegisterHandler("test.model.test_trigger", func(ctx context.Context, job *CronJob) error {
		handlerCalled = true
		return nil
	})

	err = s.TriggerJob(ctx, jobID)
	if err != nil {
		t.Fatalf("TriggerJob() error = %v", err)
	}
	if !handlerCalled {
		t.Error("Expected handler to be called")
	}
}

func TestCalculateNextCall_CronExpressionFallback(t *testing.T) {
	t.Parallel()
	s := &Scheduler{}
	from := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	// When cron expression is set, it currently falls through to interval-based
	job := &CronJob{
		CronExpression: "0 * * * *",
		IntervalType:   "hours",
		IntervalNumber: 1,
	}
	result := s.calculateNextCall(job, from)
	expected := from.Add(1 * time.Hour)
	if !result.Equal(expected) {
		t.Errorf("With cron expression fallback, got %v, want %v", result, expected)
	}
}

func TestIntegration_GetJob(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	s := NewScheduler(pool)

	// Insert a test job
	jobName := fmt.Sprintf("test_getjob_%d", time.Now().UnixNano())
	var jobID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, nextcall, active)
		VALUES ($1, 'test.model', 'test_get', 1, 'days', NOW() + INTERVAL '1 day', true)
		RETURNING id
	`, jobName).Scan(&jobID)
	if err != nil {
		t.Fatalf("Failed to insert test job: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_cron WHERE id = $1", jobID)
	}()

	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		t.Fatalf("GetJob() error = %v", err)
	}
	if job.Name != jobName {
		t.Errorf("Name = %q, want %q", job.Name, jobName)
	}
	if job.ModelName != "test.model" {
		t.Errorf("ModelName = %q, want 'test.model'", job.ModelName)
	}
	if job.Code != "test_get" {
		t.Errorf("Code = %q, want 'test_get'", job.Code)
	}
	if !job.Active {
		t.Error("Expected job to be active")
	}
}

func TestIntegration_GetJob_NotFound(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	s := NewScheduler(pool)

	_, err := s.GetJob(ctx, 999999999)
	if err == nil {
		t.Error("Expected error for nonexistent job")
	}
}

func TestStartStop(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	s := NewScheduler(pool)
	s.checkInterval = 100 * time.Millisecond

	// Start should set running to true
	s.Start()

	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if !running {
		t.Error("Expected scheduler to be running after Start")
	}

	// Starting again should be a no-op
	s.Start()

	// Give it a moment to run at least one cycle
	time.Sleep(150 * time.Millisecond)

	// Stop should set running to false
	s.Stop()

	s.mu.Lock()
	running = s.running
	s.mu.Unlock()
	if running {
		t.Error("Expected scheduler to not be running after Stop")
	}
}

func TestInitScheduler(t *testing.T) {
	old := globalScheduler
	defer func() { globalScheduler = old }()

	s := InitScheduler(nil)
	if s == nil {
		t.Fatal("InitScheduler should return non-nil")
	}
	if globalScheduler != s {
		t.Error("Expected globalScheduler to be set")
	}
}

func TestGetScheduler_Panic(t *testing.T) {
	old := globalScheduler
	defer func() { globalScheduler = old }()

	globalScheduler = nil
	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected panic when globalScheduler is nil")
		}
	}()
	GetScheduler()
}

// TestIntegration_UpdateJobStateStampsUTC verifies that the cron scheduler
// writes lastcall in UTC. The test host runs at +08:00, so a local time.Now()
// would land eight hours ahead of the reference UTC stamp.
func TestIntegration_UpdateJobStateStampsUTC(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	s := NewScheduler(pool)

	jobName := fmt.Sprintf("test_utc_stamp_%d", time.Now().UnixNano())
	var jobID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, nextcall, numbercall, active)
		VALUES ($1, 'test.model', 'test_utc_stamp', 1, 'days', NOW(), -1, true)
		RETURNING id
	`, jobName).Scan(&jobID)
	if err != nil {
		t.Fatalf("Failed to insert test job: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_cron WHERE id = $1", jobID)
	}()

	s.RegisterHandler("test.model.test_utc_stamp", func(ctx context.Context, job *CronJob) error {
		return nil
	})

	if err := s.TriggerJob(ctx, jobID); err != nil {
		t.Fatalf("TriggerJob() error = %v", err)
	}

	var lastCall time.Time
	if err := pool.QueryRow(ctx, "SELECT lastcall FROM ir_cron WHERE id = $1", jobID).Scan(&lastCall); err != nil {
		t.Fatalf("read lastcall: %v", err)
	}

	// The column is naive; read its wall clock as UTC.
	wall := time.Date(lastCall.Year(), lastCall.Month(), lastCall.Day(), lastCall.Hour(), lastCall.Minute(), lastCall.Second(), lastCall.Nanosecond(), time.UTC)
	nowUTC := time.Now().UTC()
	if diff := nowUTC.Sub(wall); diff < -time.Minute || diff > time.Minute {
		t.Errorf("ir_cron.lastcall = %s, want within a minute of the UTC time %s", wall, nowUTC)
	}
}
