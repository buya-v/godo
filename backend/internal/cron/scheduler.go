package cron

import (
	"github.com/robfig/cron/v3"

	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/buya-v/godo/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"
)

// ir.cron failure bookkeeping constants, mirroring the reference's
// MIN_FAILURE_COUNT_BEFORE_DEACTIVATION / MIN_DELTA_BEFORE_DEACTIVATION. A job
// is deactivated only when BOTH thresholds are reached: at least this many
// consecutive failures AND a first failure date this old.
const (
	minFailureCountBeforeDeactivation = 5
	minDeltaBeforeDeactivation        = 7 * 24 * time.Hour
)

// Scheduler runs scheduled jobs
type Scheduler struct {
	dbPool        *db.Pool
	ticker        *time.Ticker
	done          chan bool
	running       bool
	mu            sync.Mutex
	checkInterval time.Duration
	jobHandlers   map[string]JobHandler
}

// JobHandler is a function that handles a cron job
type JobHandler func(ctx context.Context, job *CronJob) error

// CronJob represents a scheduled job from ir_cron
type CronJob struct {
	ID               int64
	Name             string
	ModelName        string
	Code             string
	CronExpression   string
	IntervalNumber   int
	IntervalType     string
	NumberCall       int
	NextCall         time.Time
	LastCall         *time.Time
	Priority         int
	UserID           *int64
	Active           bool
	FailureCount     int
	FirstFailureDate *time.Time

	// tz is the cron user's time zone (res_users.tz), used to step nextcall
	// the way the reference's _reschedule_later does. Empty means UTC.
	tz string
}

// NewScheduler creates a new scheduler
func NewScheduler(dbPool *db.Pool) *Scheduler {
	return &Scheduler{
		dbPool:        dbPool,
		done:          make(chan bool),
		checkInterval: 60 * time.Second, // Check every minute
		jobHandlers:   make(map[string]JobHandler),
	}
}

// RegisterHandler registers a handler for a model.method combination
func (s *Scheduler) RegisterHandler(modelMethod string, handler JobHandler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobHandlers[modelMethod] = handler
	log.Info().Str("handler", modelMethod).Msg("Registered cron handler")
}

// Start starts the scheduler
func (s *Scheduler) Start() {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.ticker = time.NewTicker(s.checkInterval)
	s.mu.Unlock()

	log.Info().Dur("interval", s.checkInterval).Msg("Starting cron scheduler")

	go func() {
		s.AuditHandlers(context.Background())

		// Run immediately on startup
		s.runPendingJobs()

		for {
			select {
			case <-s.ticker.C:
				s.runPendingJobs()
			case <-s.done:
				log.Info().Msg("Cron scheduler stopped")
				return
			}
		}
	}()
}

// Stop stops the scheduler
func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return
	}

	s.running = false
	if s.ticker != nil {
		s.ticker.Stop()
	}
	s.done <- true
}

// runPendingJobs runs all jobs that are due
func (s *Scheduler) runPendingJobs() {
	ctx := context.Background()

	jobs, err := s.getPendingJobs(ctx)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get pending cron jobs")
		return
	}

	if len(jobs) == 0 {
		return
	}

	log.Debug().Int("count", len(jobs)).Msg("Running pending cron jobs")

	// The candidate list comes from an unlocked SELECT (as the reference's
	// _get_all_ready_jobs does); each job is then claimed individually so two
	// workers cannot run the same row.
	for _, job := range jobs {
		s.runPendingJob(ctx, job.ID)
	}
}

// runPendingJob claims and executes a single due job inside its own
// transaction. The row lock taken by the claim is held until the transaction
// commits, so a concurrent worker's claim skips the job; if this worker
// crashes before commit the transaction rolls back and releases the lock,
// leaving the job available for another worker to retry.
func (s *Scheduler) runPendingJob(ctx context.Context, id int64) {
	tx, err := s.dbPool.Begin(ctx)
	if err != nil {
		log.Error().Err(err).Int64("id", id).Msg("Failed to begin cron job transaction")
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	txPool := s.dbPool.WithTx(tx)
	job, err := s.claimJob(ctx, txPool, id)
	if err != nil {
		log.Error().Err(err).Int64("id", id).Msg("Failed to claim cron job")
		return
	}
	if job == nil {
		// Another worker holds the row, or it is no longer due.
		return
	}

	execErr := s.executeJob(ctx, job)
	if err := s.updateJobState(ctx, txPool, job, execErr); err != nil {
		log.Error().Err(err).Int64("id", id).Msg("Failed to update job state")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Error().Err(err).Int64("id", id).Msg("Failed to commit cron job")
		return
	}
	committed = true
}

// claimJob acquires a due job for this worker with FOR NO KEY UPDATE SKIP
// LOCKED, mirroring the reference's _acquire_one_job. A row another worker has
// claimed is skipped (SKIP LOCKED) rather than waited on; a nil job with a nil
// error means the job was skipped. The lock lasts until the surrounding
// transaction ends, so the caller must hold one.
func (s *Scheduler) claimJob(ctx context.Context, pool *db.Pool, id int64) (*CronJob, error) {
	var job CronJob
	err := pool.QueryRow(ctx, `
		SELECT c.id, c.name, COALESCE(c.model_name, ''), COALESCE(c.code, ''),
		       COALESCE(c.cron_expression, ''), COALESCE(c.interval_number, 1),
		       COALESCE(c.interval_type, 'days'), COALESCE(c.numbercall, -1),
		       c.nextcall, c.lastcall, COALESCE(c.priority, 10),
		       c.user_id, c.active, COALESCE(c.failure_count, 0), c.first_failure_date,
		       COALESCE(u.tz, '')
		FROM ir_cron c
		LEFT JOIN res_users u ON u.id = c.user_id
		WHERE c.id = $1
		  AND c.active = TRUE
		  AND c.nextcall <= NOW()
		  AND (c.numbercall = -1 OR c.numbercall > 0)
		FOR NO KEY UPDATE OF c SKIP LOCKED
	`, id).Scan(
		&job.ID, &job.Name, &job.ModelName, &job.Code,
		&job.CronExpression, &job.IntervalNumber, &job.IntervalType,
		&job.NumberCall, &job.NextCall, &job.LastCall,
		&job.Priority, &job.UserID, &job.Active,
		&job.FailureCount, &job.FirstFailureDate, &job.tz,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// getPendingJobs gets jobs that are due for execution
func (s *Scheduler) getPendingJobs(ctx context.Context) ([]CronJob, error) {
	rows, err := s.dbPool.Query(ctx, `
		SELECT id, name, COALESCE(model_name, ''), COALESCE(code, ''),
		       COALESCE(cron_expression, ''), COALESCE(interval_number, 1),
		       COALESCE(interval_type, 'days'), COALESCE(numbercall, -1),
		       nextcall, lastcall, COALESCE(priority, 10),
		       user_id, active
		FROM ir_cron
		WHERE active = TRUE
		  AND nextcall <= NOW()
		  AND (numbercall = -1 OR numbercall > 0)
		ORDER BY failure_count ASC, priority ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var jobs []CronJob
	for rows.Next() {
		var job CronJob
		if err := rows.Scan(
			&job.ID, &job.Name, &job.ModelName, &job.Code,
			&job.CronExpression, &job.IntervalNumber, &job.IntervalType,
			&job.NumberCall, &job.NextCall, &job.LastCall,
			&job.Priority, &job.UserID, &job.Active,
		); err != nil {
			log.Warn().Err(err).Msg("Failed to scan cron job")
			continue
		}
		jobs = append(jobs, job)
	}

	return jobs, nil
}

// executeJob runs a single job's handler and returns the handler error (nil
// when it succeeded). A job with no registered handler returns an error. It does not write the
// cron row; the caller records the outcome through updateJobState.
func (s *Scheduler) executeJob(ctx context.Context, job *CronJob) error {
	log.Info().
		Int64("id", job.ID).
		Str("name", job.Name).
		Str("model", job.ModelName).
		Str("code", job.Code).
		Msg("Executing cron job")

	startTime := time.Now()

	// Find handler
	handlerKey := job.ModelName + "." + job.Code
	s.mu.Lock()
	handler, hasHandler := s.jobHandlers[handlerKey]
	s.mu.Unlock()

	var execError error
	if hasHandler {
		execError = handler(ctx, job)
	} else {
		// A job nothing can run is a failure, not a success: the reference
		// raises when it cannot resolve the callable. Returning an error lets
		// updateJobState count it and stamp first_failure_date.
		execError = fmt.Errorf("no handler registered for cron job %d (%q): key %q", job.ID, job.Name, handlerKey)
	}

	duration := time.Since(startTime)

	if execError != nil {
		log.Error().
			Err(execError).
			Int64("id", job.ID).
			Dur("duration", duration).
			Msg("Cron job failed")
	} else {
		log.Info().
			Int64("id", job.ID).
			Dur("duration", duration).
			Msg("Cron job completed")
	}

	return execError
}

// updateJobState reschedules the job after an execution and records the
// reference's failure bookkeeping. A successful run
// leaves failure_count at 0 and first_failure_date unset; a failed run
// increments failure_count and stamps first_failure_date when it was empty, and
// deactivates the job once BOTH minFailureCountBeforeDeactivation failures and
// minDeltaBeforeDeactivation since the first failure have been reached (in
// which case the counters are reset, as the reference does).
func (s *Scheduler) updateJobState(ctx context.Context, pool *db.Pool, job *CronJob, execErr error) error {
	now := time.Now().UTC() // timestamp columns hold UTC, as in the reference
	nextCall := s.rescheduleLater(job, now)

	// Decrease numbercall if not unlimited
	var newNumberCall int
	if job.NumberCall > 0 {
		newNumberCall = job.NumberCall - 1
	} else {
		newNumberCall = job.NumberCall // Keep -1 for unlimited
	}

	// Deactivate if numbercall reached 0
	active := newNumberCall != 0

	failureCount := job.FailureCount
	var firstFailureDate *time.Time
	if job.FirstFailureDate != nil {
		ffd := *job.FirstFailureDate
		firstFailureDate = &ffd
	}

	if execErr != nil {
		failureCount++
		if firstFailureDate == nil {
			firstFailureDate = &now
		}
		if failureCount >= minFailureCountBeforeDeactivation &&
			firstFailureDate.Add(minDeltaBeforeDeactivation).Before(now) {
			failureCount = 0
			firstFailureDate = nil
			active = false
		}
	} else {
		failureCount = 0
		firstFailureDate = nil
	}

	_, err := pool.Exec(ctx, `
		UPDATE ir_cron
		SET lastcall = $1, nextcall = $2, numbercall = $3, active = $4,
		    failure_count = $5, first_failure_date = $6, write_date = NOW()
		WHERE id = $7
	`, now, nextCall, newNumberCall, active, failureCount, firstFailureDate, job.ID)

	return err
}

// updateJobStateAfterManualTrigger records a manual run the way
// ir.cron.method_direct_trigger does: it stamps lastcall and write_date and
// nothing else. The reference does not reschedule on a manual trigger, so
// nextcall keeps its previous value, and a manual run never consumes a
// scheduled call: numbercall and active are untouched too. (numbercall is a
// godo-only column the reference removed; a manual run is not a scheduled
// call, so godo must not decrement it here.) The failure bookkeeping columns
// are likewise left alone. godo's legacy TriggerJob path (a cron with no
// linked ir.actions.server) uses this.
func (s *Scheduler) updateJobStateAfterManualTrigger(ctx context.Context, job *CronJob) error {
	_, err := s.dbPool.Exec(ctx, `
		UPDATE ir_cron
		SET lastcall = $1, write_date = NOW()
		WHERE id = $2
	`, time.Now().UTC(), job.ID)

	return err
}

// rescheduleLater computes the next execution time the way the reference's
// _reschedule_later does: it advances the job's PREVIOUS nextcall by whole
// intervals until it is strictly after now, so a job that ran late keeps its
// original phase (its time of day) instead of restarting the interval from
// now. As in the reference, the comparison and the stepping happen in the cron
// user's time zone (fields.Datetime.context_timestamp), so a daily job keeps
// its local wall-clock time across a daylight-saving change, and the result is
// converted back to UTC. A job scheduled by a cron_expression -- a godo-only
// column, the reference has no such field -- keeps calculateNextCall's
// expression path, and a row with no usable previous phase falls back to it
// too.
func (s *Scheduler) rescheduleLater(job *CronJob, now time.Time) time.Time {
	if job.CronExpression != "" || job.NextCall.IsZero() || job.IntervalNumber <= 0 {
		return s.calculateNextCall(job, now)
	}
	loc := cronLocation(job.tz)
	nowLocal := now.In(loc)
	nextCall := job.NextCall.UTC().In(loc)
	for !nextCall.After(nowLocal) {
		advanced := addInterval(nextCall, job.IntervalType, job.IntervalNumber)
		if !advanced.After(nextCall) {
			// Non-advancing interval: do not loop forever, keep the previous
			// from-now behaviour for such a row.
			return s.calculateNextCall(job, now)
		}
		nextCall = advanced
	}
	return nextCall.UTC()
}

// cronLocation resolves the time zone a job's nextcall is stepped in, mirroring
// the reference's _reschedule_later, which evaluates nextcall in the cron
// user's time zone (context_timestamp uses the user's tz). An empty id/name or
// a zone name that does not load falls back to UTC, as
// fields.Datetime.context_timestamp does.
func cronLocation(tz string) *time.Location {
	if tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	return time.UTC
}

// addInterval advances t by one interval of the given type and count, mirroring
// the reference's _intervalTypes table (including the month case, which clamps
// to the last day of the target month). An unknown type advances by one day,
// matching calculateNextCall's default.
func addInterval(t time.Time, intervalType string, n int) time.Time {
	switch intervalType {
	case "minutes":
		return t.Add(time.Duration(n) * time.Minute)
	case "hours":
		return t.Add(time.Duration(n) * time.Hour)
	case "days":
		return t.AddDate(0, 0, n)
	case "weeks":
		return t.AddDate(0, 0, n*7)
	case "months":
		return addMonthsClamped(t, n)
	default:
		return t.AddDate(0, 0, 1)
	}
}

// addMonthsClamped advances t by n months, clamping the day to the last day of
// the target month. Go's time.AddDate normalises Jan 31 + 1 month to Mar 3;
// dateutil.relativedelta(months=n) -- which the reference uses -- clamps to the
// last day of the target month instead (Jan 31 -> Feb 28/29). Because each step
// starts from the previous nextcall, a clamped day is kept for later steps
// (Feb 28 + 1 month = Mar 28), which is what relativedelta produces too.
func addMonthsClamped(t time.Time, n int) time.Time {
	year, month, day := t.Date()
	hour, min, sec := t.Clock()
	loc := t.Location()

	firstOfTarget := time.Date(year, month+time.Month(n), 1, hour, min, sec, t.Nanosecond(), loc)
	lastDay := firstOfTarget.AddDate(0, 1, -1).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), day, hour, min, sec, t.Nanosecond(), loc)
}

// calculateNextCall calculates the next execution time
func (s *Scheduler) calculateNextCall(job *CronJob, from time.Time) time.Time {
	// Use cron expression if available
	if job.CronExpression != "" {
		parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
		schedule, err := parser.Parse(job.CronExpression)
		if err == nil {
			return schedule.Next(from)
		}
		log.Warn().Err(err).Str("expression", job.CronExpression).Msg("Failed to parse cron expression, falling back to interval")
	}

	// Calculate based on interval
	switch job.IntervalType {
	case "minutes":
		return from.Add(time.Duration(job.IntervalNumber) * time.Minute)
	case "hours":
		return from.Add(time.Duration(job.IntervalNumber) * time.Hour)
	case "days":
		return from.AddDate(0, 0, job.IntervalNumber)
	case "weeks":
		return from.AddDate(0, 0, job.IntervalNumber*7)
	case "months":
		return from.AddDate(0, job.IntervalNumber, 0)
	default:
		return from.AddDate(0, 0, 1) // Default to daily
	}
}

// GetJob retrieves a job by ID
func (s *Scheduler) GetJob(ctx context.Context, id int64) (*CronJob, error) {
	var job CronJob
	err := s.dbPool.QueryRow(ctx, `
		SELECT id, name, COALESCE(model_name, ''), COALESCE(code, ''),
		       COALESCE(cron_expression, ''), COALESCE(interval_number, 1),
		       COALESCE(interval_type, 'days'), COALESCE(numbercall, -1),
		       nextcall, lastcall, COALESCE(priority, 10),
		       user_id, active
		FROM ir_cron
		WHERE id = $1
	`, id).Scan(
		&job.ID, &job.Name, &job.ModelName, &job.Code,
		&job.CronExpression, &job.IntervalNumber, &job.IntervalType,
		&job.NumberCall, &job.NextCall, &job.LastCall,
		&job.Priority, &job.UserID, &job.Active,
	)
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// ListJobs returns all cron jobs
func (s *Scheduler) ListJobs(ctx context.Context) ([]CronJob, error) {
	rows, err := s.dbPool.Query(ctx, `
		SELECT id, name, COALESCE(model_name, ''), COALESCE(code, ''),
		       COALESCE(cron_expression, ''), COALESCE(interval_number, 1),
		       COALESCE(interval_type, 'days'), COALESCE(numbercall, -1),
		       nextcall, lastcall, COALESCE(priority, 10),
		       user_id, active
		FROM ir_cron
		ORDER BY priority ASC, name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var jobs []CronJob
	for rows.Next() {
		var job CronJob
		if err := rows.Scan(
			&job.ID, &job.Name, &job.ModelName, &job.Code,
			&job.CronExpression, &job.IntervalNumber, &job.IntervalType,
			&job.NumberCall, &job.NextCall, &job.LastCall,
			&job.Priority, &job.UserID, &job.Active,
		); err != nil {
			continue
		}
		jobs = append(jobs, job)
	}

	return jobs, nil
}

// TriggerJob manually triggers a job execution. Like the reference's
// ir.cron.method_direct_trigger, it does not reschedule and does not touch
// numbercall, active, failure_count or first_failure_date; only lastcall and
// write_date move.
func (s *Scheduler) TriggerJob(ctx context.Context, id int64) error {
	job, err := s.GetJob(ctx, id)
	if err != nil {
		return err
	}

	_ = s.executeJob(ctx, job)
	return s.updateJobStateAfterManualTrigger(ctx, job)
}

// Global scheduler instance
var globalScheduler *Scheduler

// InitScheduler initializes the global scheduler
func InitScheduler(dbPool *db.Pool) *Scheduler {
	globalScheduler = NewScheduler(dbPool)
	return globalScheduler
}

// GetScheduler returns the global scheduler
func GetScheduler() *Scheduler {
	if globalScheduler == nil {
		panic("cron scheduler not initialized")
	}
	return globalScheduler
}

// GetSchedulerOrNil returns the global scheduler or nil
func GetSchedulerOrNil() *Scheduler {
	return globalScheduler
}

// AuditHandlers logs one error line for every active ir_cron row that nothing
// can run: its model_name||'.'||code key has no registered handler and it does
// not delegate to an ir_actions_server_id. It only logs; it never modifies a
// row and never blocks startup. It returns the number of unrunnable rows.
func (s *Scheduler) AuditHandlers(ctx context.Context) int {
	rows, err := s.dbPool.Query(ctx, `
		SELECT id, name, COALESCE(model_name, '') || '.' || COALESCE(code, '')
		FROM ir_cron
		WHERE active = TRUE AND ir_actions_server_id IS NULL
		ORDER BY id
	`)
	if err != nil {
		log.Error().Err(err).Msg("Cron handler audit failed to read ir_cron")
		return 0
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var (
			id   int64
			name string
			key  string
		)
		if err := rows.Scan(&id, &name, &key); err != nil {
			log.Warn().Err(err).Msg("Cron handler audit failed to scan a row")
			continue
		}
		s.mu.Lock()
		_, ok := s.jobHandlers[key]
		s.mu.Unlock()
		if ok {
			continue
		}
		count++
		log.Error().
			Int64("id", id).
			Str("name", name).
			Str("handler", key).
			Msg("Active cron job has no registered handler and no server action; every run will fail")
	}
	if count > 0 {
		log.Error().Int("count", count).Msg("Cron handler audit: active jobs with nothing to run")
	}
	return count
}
