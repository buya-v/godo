package cron

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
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

// insertDueCron inserts an ir.cron row that is due (nextcall in the past,
// unlimited numbercall, active) and removes it on cleanup. The returned id is
// safe to hand to runPendingJob / claimJob.
func insertDueCron(t *testing.T, pool *db.Pool, name, model, code string) int64 {
	t.Helper()
	ctx := context.Background()

	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, nextcall, numbercall, active)
		VALUES ($1, $2, $3, 1, 'days', NOW() - INTERVAL '1 minute', -1, true)
		RETURNING id
	`, name, model, code).Scan(&id)
	if err != nil {
		t.Fatalf("insert due cron job: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM ir_cron WHERE id = $1", id)
	})
	return id
}

// TestIntegration_ClaimJobIsExclusive verifies the FOR NO KEY UPDATE SKIP
// LOCKED claim: while one worker holds the row, a second worker's claim skips
// it rather than blocking or returning it.
func TestIntegration_ClaimJobIsExclusive(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	id := insertDueCron(t, pool, fmt.Sprintf("test_claim_excl_%d", time.Now().UnixNano()), "test.model", "claim_excl")

	tx1, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx1: %v", err)
	}
	defer func() { _ = tx1.Rollback(ctx) }()

	job1, err := s.claimJob(ctx, pool.WithTx(tx1), id)
	if err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if job1 == nil {
		t.Fatal("first claim returned no job, want the due row")
	}

	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx2: %v", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()

	job2, err := s.claimJob(ctx, pool.WithTx(tx2), id)
	if err != nil {
		t.Fatalf("second claim: %v", err)
	}
	if job2 != nil {
		t.Error("second claim returned the row another worker holds; SKIP LOCKED did not skip it")
	}
}

// TestIntegration_ClaimJobReleasedOnRollback is the crash leg: if the worker
// holding the claim rolls back (crashes before commit) the row lock is
// released and the job is claimable again for a retry.
func TestIntegration_ClaimJobReleasedOnRollback(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	id := insertDueCron(t, pool, fmt.Sprintf("test_claim_crash_%d", time.Now().UnixNano()), "test.model", "claim_crash")

	tx1, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx1: %v", err)
	}
	job1, err := s.claimJob(ctx, pool.WithTx(tx1), id)
	if err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if job1 == nil {
		t.Fatal("first claim returned no job")
	}
	// Simulate the worker crashing before it commits.
	if err := tx1.Rollback(ctx); err != nil {
		t.Fatalf("rollback tx1: %v", err)
	}

	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx2: %v", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()
	job2, err := s.claimJob(ctx, pool.WithTx(tx2), id)
	if err != nil {
		t.Fatalf("second claim: %v", err)
	}
	if job2 == nil {
		t.Error("job was not reclaimable after the first worker rolled back")
	}
}

// TestIntegration_ConcurrentWorkersRunJobOnce runs one due job through two
// workers whose executions overlap: the first holds the row inside its handler
// while the second tries to claim it. The handler must run exactly once.
func TestIntegration_ConcurrentWorkersRunJobOnce(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	id := insertDueCron(t, pool, fmt.Sprintf("test_run_once_%d", time.Now().UnixNano()), "test.model", "run_once")

	var calls int32
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	s.RegisterHandler("test.model.run_once", func(ctx context.Context, job *CronJob) error {
		if atomic.AddInt32(&calls, 1) == 1 {
			entered <- struct{}{}
			<-release
		}
		return nil
	})

	done := make(chan struct{})
	go func() {
		s.runPendingJob(ctx, id)
		close(done)
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first worker never entered the handler")
	}

	// The first worker holds the row; the second must skip it.
	s.runPendingJob(ctx, id)

	close(release)
	<-done

	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("handler ran %d times under two concurrent workers, want 1", got)
	}
}

// TestIntegration_FailingHandlerIncrementsFailureCount verifies the retry leg:
// a handler error increments failure_count, stamps first_failure_date, leaves
// the job active and still stamps lastcall.
func TestIntegration_FailingHandlerIncrementsFailureCount(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	id := insertDueCron(t, pool, fmt.Sprintf("test_fail_inc_%d", time.Now().UnixNano()), "test.model", "fail_inc")
	s.RegisterHandler("test.model.fail_inc", func(ctx context.Context, job *CronJob) error {
		return errors.New("handler boom")
	})

	s.runPendingJob(ctx, id)

	var (
		failureCount     int
		firstFailureDate *time.Time
		lastCall         *time.Time
		active           bool
	)
	if err := pool.QueryRow(ctx, `
		SELECT failure_count, first_failure_date, lastcall, active
		FROM ir_cron WHERE id = $1
	`, id).Scan(&failureCount, &firstFailureDate, &lastCall, &active); err != nil {
		t.Fatalf("read job row: %v", err)
	}
	if failureCount != 1 {
		t.Errorf("failure_count = %d, want 1", failureCount)
	}
	if firstFailureDate == nil {
		t.Error("first_failure_date is NULL, want it stamped on the first failure")
	}
	if lastCall == nil {
		t.Error("lastcall is NULL, want it stamped after a failed run")
	}
	if !active {
		t.Error("job was deactivated after a single failure")
	}
}

// TestIntegration_MissingHandlerIsAFailure verifies that a due job whose key
// matches no registered handler is recorded as a failure, not a success.
func TestIntegration_MissingHandlerIsAFailure(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	id := insertDueCron(t, pool, fmt.Sprintf("test_missing_handler_%d", time.Now().UnixNano()), "test.model", "no_such_handler")

	s.runPendingJob(ctx, id)

	var (
		failureCount     int
		firstFailureDate *time.Time
		lastCall         *time.Time
		active           bool
	)
	if err := pool.QueryRow(ctx, `
		SELECT failure_count, first_failure_date, lastcall, active
		FROM ir_cron WHERE id = $1
	`, id).Scan(&failureCount, &firstFailureDate, &lastCall, &active); err != nil {
		t.Fatalf("read job row: %v", err)
	}
	if failureCount != 1 {
		t.Errorf("failure_count = %d, want 1 for a job with no handler", failureCount)
	}
	if firstFailureDate == nil {
		t.Error("first_failure_date is NULL, want it stamped when no handler exists")
	}
	if lastCall == nil {
		t.Error("lastcall is NULL, want it stamped after a failed run")
	}
	if !active {
		t.Error("job was deactivated after a single failure")
	}
}

// TestIntegration_SuccessResetsFailureFields verifies that a successful run
// clears both failure fields.
func TestIntegration_SuccessResetsFailureFields(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	name := fmt.Sprintf("test_success_reset_%d", time.Now().UnixNano())
	id := insertDueCron(t, pool, name, "test.model", "success_reset")
	if _, err := pool.Exec(ctx, `
		UPDATE ir_cron SET failure_count = 3, first_failure_date = NOW() - INTERVAL '2 days' WHERE id = $1
	`, id); err != nil {
		t.Fatalf("seed failure fields: %v", err)
	}
	s.RegisterHandler("test.model.success_reset", func(ctx context.Context, job *CronJob) error {
		return nil
	})

	s.runPendingJob(ctx, id)

	var (
		failureCount     int
		firstFailureDate *time.Time
		active           bool
	)
	if err := pool.QueryRow(ctx, `
		SELECT failure_count, first_failure_date, active FROM ir_cron WHERE id = $1
	`, id).Scan(&failureCount, &firstFailureDate, &active); err != nil {
		t.Fatalf("read job row: %v", err)
	}
	if failureCount != 0 {
		t.Errorf("failure_count = %d, want 0 after success", failureCount)
	}
	if firstFailureDate != nil {
		t.Errorf("first_failure_date = %v, want NULL after success", firstFailureDate)
	}
	if !active {
		t.Error("job should stay active after a success")
	}
}

// TestIntegration_DeactivatesAfterFiveFailuresOverSevenDays verifies the
// deactivation leg: the fifth consecutive failure whose first failure is at
// least seven days old deactivates the job and resets both counters.
func TestIntegration_DeactivatesAfterFiveFailuresOverSevenDays(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	name := fmt.Sprintf("test_deactivate_%d", time.Now().UnixNano())
	id := insertDueCron(t, pool, name, "test.model", "deactivate")
	if _, err := pool.Exec(ctx, `
		UPDATE ir_cron SET failure_count = 4, first_failure_date = NOW() - INTERVAL '8 days' WHERE id = $1
	`, id); err != nil {
		t.Fatalf("seed failure fields: %v", err)
	}
	s.RegisterHandler("test.model.deactivate", func(ctx context.Context, job *CronJob) error {
		return errors.New("still failing")
	})

	s.runPendingJob(ctx, id)

	var (
		failureCount     int
		firstFailureDate *time.Time
		active           bool
	)
	if err := pool.QueryRow(ctx, `
		SELECT failure_count, first_failure_date, active FROM ir_cron WHERE id = $1
	`, id).Scan(&failureCount, &firstFailureDate, &active); err != nil {
		t.Fatalf("read job row: %v", err)
	}
	if active {
		t.Error("job should be deactivated after 5 failures spanning 7+ days")
	}
	if failureCount != 0 {
		t.Errorf("failure_count = %d, want reset to 0 on deactivation", failureCount)
	}
	if firstFailureDate != nil {
		t.Errorf("first_failure_date = %v, want NULL on deactivation", firstFailureDate)
	}
}

// TestIntegration_NotDeactivatedWhenFailureStreakIsRecent verifies that BOTH
// thresholds are required: a fifth failure whose first failure is younger than
// seven days keeps the job active and the counter at 5.
func TestIntegration_NotDeactivatedWhenFailureStreakIsRecent(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	name := fmt.Sprintf("test_no_deactivate_%d", time.Now().UnixNano())
	id := insertDueCron(t, pool, name, "test.model", "no_deactivate")
	if _, err := pool.Exec(ctx, `
		UPDATE ir_cron SET failure_count = 4, first_failure_date = NOW() - INTERVAL '1 day' WHERE id = $1
	`, id); err != nil {
		t.Fatalf("seed failure fields: %v", err)
	}
	s.RegisterHandler("test.model.no_deactivate", func(ctx context.Context, job *CronJob) error {
		return errors.New("still failing")
	})

	s.runPendingJob(ctx, id)

	var (
		failureCount     int
		firstFailureDate *time.Time
		active           bool
	)
	if err := pool.QueryRow(ctx, `
		SELECT failure_count, first_failure_date, active FROM ir_cron WHERE id = $1
	`, id).Scan(&failureCount, &firstFailureDate, &active); err != nil {
		t.Fatalf("read job row: %v", err)
	}
	if !active {
		t.Error("job was deactivated before the 7-day threshold was reached")
	}
	if failureCount != 5 {
		t.Errorf("failure_count = %d, want 5", failureCount)
	}
	if firstFailureDate == nil {
		t.Error("first_failure_date should still be set on an active failing job")
	}
}

// TestIntegration_ManualTriggerLeavesFailureFields verifies that a manual
// trigger never touches failure_count / first_failure_date, matching
// ir.cron.method_direct_trigger.
func TestIntegration_ManualTriggerLeavesFailureFields(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	name := fmt.Sprintf("test_manual_failure_%d", time.Now().UnixNano())
	id := insertDueCron(t, pool, name, "test.model", "manual_failure")
	var seeded time.Time
	if err := pool.QueryRow(ctx, `
		UPDATE ir_cron SET failure_count = 2, first_failure_date = NOW() - INTERVAL '3 days' WHERE id = $1
		RETURNING first_failure_date
	`, id).Scan(&seeded); err != nil {
		t.Fatalf("seed failure fields: %v", err)
	}
	s.RegisterHandler("test.model.manual_failure", func(ctx context.Context, job *CronJob) error {
		return nil
	})

	if err := s.TriggerJob(ctx, id); err != nil {
		t.Fatalf("TriggerJob() error = %v", err)
	}

	var (
		failureCount     int
		firstFailureDate *time.Time
	)
	if err := pool.QueryRow(ctx, `
		SELECT failure_count, first_failure_date FROM ir_cron WHERE id = $1
	`, id).Scan(&failureCount, &firstFailureDate); err != nil {
		t.Fatalf("read job row: %v", err)
	}
	if failureCount != 2 {
		t.Errorf("failure_count = %d, want 2 (manual trigger must not touch it)", failureCount)
	}
	if firstFailureDate == nil {
		t.Fatal("first_failure_date is NULL, want the seeded value")
	}
	if !firstFailureDate.Equal(seeded) {
		t.Errorf("first_failure_date = %v, want %v untouched", firstFailureDate, seeded)
	}
}

// TestIntegration_ManualTriggerLeavesSchedule verifies that a manual trigger
// leaves nextcall and numbercall untouched. The reference's
// ir.cron.method_direct_trigger only stamps lastcall, so a manual run neither
// reschedules the cron nor consumes one of its scheduled runs.
func TestIntegration_ManualTriggerLeavesSchedule(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	name := fmt.Sprintf("test_manual_schedule_%d", time.Now().UnixNano())
	// A fixed future nextcall and a bounded numbercall so that a reschedule or a
	// decrement would both be visible.
	nextCall := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	var id int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, nextcall, numbercall, active)
		VALUES ($1, 'test.model', 'manual_schedule', 1, 'days', $2, 3, true)
		RETURNING id
	`, name, nextCall).Scan(&id); err != nil {
		t.Fatalf("insert test job: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM ir_cron WHERE id = $1", id)
	})

	s.RegisterHandler("test.model.manual_schedule", func(ctx context.Context, job *CronJob) error {
		return nil
	})

	if err := s.TriggerJob(ctx, id); err != nil {
		t.Fatalf("TriggerJob() error = %v", err)
	}

	var (
		lastCall   *time.Time
		gotNext    time.Time
		numberCall int
		active     bool
	)
	if err := pool.QueryRow(ctx, `
		SELECT lastcall, nextcall, numbercall, active FROM ir_cron WHERE id = $1
	`, id).Scan(&lastCall, &gotNext, &numberCall, &active); err != nil {
		t.Fatalf("read job row: %v", err)
	}
	if lastCall == nil {
		t.Error("lastcall was not stamped by a manual trigger")
	}
	// The column is naive and holds a UTC wall clock; compare its wall fields.
	gotUTC := time.Date(gotNext.Year(), gotNext.Month(), gotNext.Day(), gotNext.Hour(), gotNext.Minute(), gotNext.Second(), gotNext.Nanosecond(), time.UTC)
	if !gotUTC.Equal(nextCall) {
		t.Errorf("nextcall = %s, want %s unchanged (a manual trigger must not reschedule)", gotUTC, nextCall)
	}
	if numberCall != 3 {
		t.Errorf("numbercall = %d, want 3 unchanged (a manual run is not a scheduled call)", numberCall)
	}
	if !active {
		t.Error("active = false, want true unchanged")
	}
}

// TestIntegration_NumberCallLimitsRuns pins numbercall's behaviour, the reason
// TECH-003c keeps the column as a deliberate godo extension: the reference's
// ir.cron has no bounded-run count. A due job with numbercall 1 runs once, is
// left at numbercall 0 and inactive, and is not claimable again.
func TestIntegration_NumberCallLimitsRuns(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	name := fmt.Sprintf("test_numbercall_%d", time.Now().UnixNano())
	var id int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, nextcall, numbercall, active)
		VALUES ($1, 'test.model', 'numbercall_limit', 1, 'days', NOW() - INTERVAL '1 minute', 1, true)
		RETURNING id
	`, name).Scan(&id); err != nil {
		t.Fatalf("insert test job: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM ir_cron WHERE id = $1", id)
	})

	var runs int
	s.RegisterHandler("test.model.numbercall_limit", func(ctx context.Context, job *CronJob) error {
		runs++
		return nil
	})

	s.runPendingJob(ctx, id)

	var (
		numberCall int
		active     bool
	)
	if err := pool.QueryRow(ctx, `SELECT numbercall, active FROM ir_cron WHERE id = $1`, id).
		Scan(&numberCall, &active); err != nil {
		t.Fatalf("read job row: %v", err)
	}
	if runs != 1 {
		t.Errorf("numbercall 1 job ran %d times, want 1", runs)
	}
	if numberCall != 0 {
		t.Errorf("numbercall = %d, want 0 after the single run", numberCall)
	}
	if active {
		t.Error("active = true, want false once numbercall is exhausted")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	again, err := s.claimJob(ctx, pool.WithTx(tx), id)
	if err != nil {
		t.Fatalf("claim exhausted job: %v", err)
	}
	if again != nil {
		t.Error("a numbercall-exhausted job was claimable again; the bounded-run limit was not honoured")
	}
}

// TestIntegration_GetPendingJobsOrdersByFailureCount pins the reference's
// ORDER BY failure_count, priority, id: of two due jobs with equal priority,
// the one that keeps failing (failure_count 2) is claimed after the healthy one
// (failure_count 0), even though its nextcall is earlier, so the old
// priority/nextcall order would have picked it first.
func TestIntegration_GetPendingJobsOrdersByFailureCount(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	healthyID := insertDueCron(t, pool, fmt.Sprintf("test_order_healthy_%d", time.Now().UnixNano()), "test.model", "order_healthy")
	failingID := insertDueCron(t, pool, fmt.Sprintf("test_order_failing_%d", time.Now().UnixNano()), "test.model", "order_failing")

	// Equal priority. The failing job also has the earlier nextcall, so an
	// order that is not failure_count-first would rank it before the healthy
	// job.
	if _, err := pool.Exec(ctx, `
		UPDATE ir_cron
		SET priority = 5, failure_count = 2, nextcall = NOW() - INTERVAL '30 minutes'
		WHERE id = $1
	`, failingID); err != nil {
		t.Fatalf("seed failing job: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE ir_cron SET priority = 5 WHERE id = $1`, healthyID); err != nil {
		t.Fatalf("seed healthy job: %v", err)
	}

	jobs, err := s.getPendingJobs(ctx)
	if err != nil {
		t.Fatalf("getPendingJobs: %v", err)
	}

	healthyPos, failingPos := -1, -1
	for i, job := range jobs {
		switch job.ID {
		case healthyID:
			healthyPos = i
		case failingID:
			failingPos = i
		}
	}
	if healthyPos == -1 || failingPos == -1 {
		t.Fatalf("both due jobs must be returned: healthy position %d, failing position %d", healthyPos, failingPos)
	}
	if healthyPos > failingPos {
		t.Errorf("failing job (failure_count 2) ordered at position %d before the healthy job at %d; want failure_count first", failingPos, healthyPos)
	}
}

// TestIntegration_RescheduleLaterKeepsPhase pins _reschedule_later's phase
// preservation: a daily job whose previous nextcall was 3 days and 2 hours ago
// has advanced by whole days until it passes now, landing 22 hours from now at
// the job's original time of day -- not 24 hours from now, which is what
// restarting the interval from now would produce.
func TestIntegration_RescheduleLaterKeepsPhase(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	name := fmt.Sprintf("test_phase_%d", time.Now().UnixNano())
	var id int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, nextcall, numbercall, active)
		VALUES ($1, 'test.model', 'phase', 1, 'days', NOW() - INTERVAL '3 days 2 hours', -1, true)
		RETURNING id
	`, name).Scan(&id); err != nil {
		t.Fatalf("insert phase job: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM ir_cron WHERE id = $1", id)
	})

	s.RegisterHandler("test.model.phase", func(ctx context.Context, job *CronJob) error {
		return nil
	})

	s.runPendingJob(ctx, id)

	var lastCall, nextCall time.Time
	if err := pool.QueryRow(ctx, "SELECT lastcall, nextcall FROM ir_cron WHERE id = $1", id).Scan(&lastCall, &nextCall); err != nil {
		t.Fatalf("read job row: %v", err)
	}

	// The columns are naive and hold UTC wall clocks.
	lastUTC := time.Date(lastCall.Year(), lastCall.Month(), lastCall.Day(), lastCall.Hour(), lastCall.Minute(), lastCall.Second(), lastCall.Nanosecond(), time.UTC)
	nextUTC := time.Date(nextCall.Year(), nextCall.Month(), nextCall.Day(), nextCall.Hour(), nextCall.Minute(), nextCall.Second(), nextCall.Nanosecond(), time.UTC)

	delta := nextUTC.Sub(lastUTC)
	if delta < 21*time.Hour+59*time.Minute || delta > 22*time.Hour+time.Minute {
		t.Errorf("nextcall is %s after lastcall, want ~22h (previous phase kept), not 24h (interval restarted from now)", delta)
	}
}

// TestIntegration_RescheduleLaterClampsMonths pins the reference's
// relativedelta month arithmetic: Jan 31 + 1 month is the last day of February
// (Feb 28/29), where Go's time.AddDate would normalise it to March 3.
func TestIntegration_RescheduleLaterClampsMonths(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	name := fmt.Sprintf("test_clamp_months_%d", time.Now().UnixNano())
	var id int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, nextcall, numbercall, active)
		VALUES ($1, 'test.model', 'clamp_months', 1, 'months', TIMESTAMP '2026-01-31 10:00:00', -1, true)
		RETURNING id
	`, name).Scan(&id); err != nil {
		t.Fatalf("insert monthly job: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM ir_cron WHERE id = $1", id)
	})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	job, err := s.claimJob(ctx, pool.WithTx(tx), id)
	if err != nil {
		t.Fatalf("claim job: %v", err)
	}
	if job == nil {
		t.Fatal("claimJob returned nil for a due row")
	}

	got := s.rescheduleLater(job, time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC))
	want := time.Date(2026, 2, 28, 10, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("rescheduleLater = %s, want %s (Jan 31 + 1 month clamps to the last day of February)", got, want)
	}
}

// TestIntegration_RescheduleLaterStepsInUserTimezone pins the reference's use of
// the cron user's time zone when it steps nextcall (fields.Datetime.
// context_timestamp in _reschedule_later). A daily job at 09:00 local in
// Europe/Berlin on the day before the March DST change steps to 09:00 local the
// next day: 08:00 UTC before the change becomes 07:00 UTC after it, while the
// local wall-clock time is unchanged.
func TestIntegration_RescheduleLaterStepsInUserTimezone(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	s := NewScheduler(pool)

	login := fmt.Sprintf("test_tz_user_%d", time.Now().UnixNano())
	var userID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, tz)
		VALUES ($1, $2, $3, $4, true, 'Europe/Berlin')
		RETURNING id
	`, "Test TZ User", login, login+"@example.com", "hashed_password").Scan(&userID); err != nil {
		t.Fatalf("insert tz user: %v", err)
	}

	name := fmt.Sprintf("test_tz_daily_%d", time.Now().UnixNano())
	var id int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_cron (name, model_name, code, interval_number, interval_type, nextcall, numbercall, active, user_id)
		VALUES ($1, 'test.model', 'tz_daily', 1, 'days', TIMESTAMP '2026-03-28 08:00:00', -1, true, $2)
		RETURNING id
	`, name, userID).Scan(&id); err != nil {
		t.Fatalf("insert tz job: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, "DELETE FROM ir_cron WHERE id = $1", id)
		_, _ = pool.Exec(bg, "DELETE FROM res_users WHERE id = $1", userID)
	})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	job, err := s.claimJob(ctx, pool.WithTx(tx), id)
	if err != nil {
		t.Fatalf("claim job: %v", err)
	}
	if job == nil {
		t.Fatal("claimJob returned nil for a due row")
	}
	if job.tz != "Europe/Berlin" {
		t.Fatalf("claimJob tz = %q, want Europe/Berlin (loaded from res_users)", job.tz)
	}

	// now is after 09:00 Berlin on March 28 (13:00 local), so exactly one daily
	// step is taken.
	got := s.rescheduleLater(job, time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC))
	want := time.Date(2026, 3, 29, 7, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("rescheduleLater = %s, want %s (09:00 Europe/Berlin the day after the DST change is 07:00 UTC)", got, want)
	}
}
