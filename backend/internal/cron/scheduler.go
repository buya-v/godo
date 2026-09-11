package cron

import (
	"github.com/robfig/cron/v3"

	"context"
	"sync"
	"time"

	"github.com/buya-v/godo/internal/db"

	"github.com/rs/zerolog/log"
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
	ID             int64
	Name           string
	ModelName      string
	Code           string
	CronExpression string
	IntervalNumber int
	IntervalType   string
	NumberCall     int
	DoAll          bool
	NextCall       time.Time
	LastCall       *time.Time
	Priority       int
	UserID         *int64
	Active         bool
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

	for _, job := range jobs {
		s.executeJob(ctx, job)
	}
}

// getPendingJobs gets jobs that are due for execution
func (s *Scheduler) getPendingJobs(ctx context.Context) ([]CronJob, error) {
	rows, err := s.dbPool.Query(ctx, `
		SELECT id, name, COALESCE(model_name, ''), COALESCE(code, ''),
		       COALESCE(cron_expression, ''), COALESCE(interval_number, 1),
		       COALESCE(interval_type, 'days'), COALESCE(numbercall, -1),
		       COALESCE(doall, FALSE), nextcall, lastcall, COALESCE(priority, 10),
		       user_id, active
		FROM ir_cron
		WHERE active = TRUE
		  AND nextcall <= NOW()
		  AND (numbercall = -1 OR numbercall > 0)
		ORDER BY priority ASC, nextcall ASC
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
			&job.NumberCall, &job.DoAll, &job.NextCall, &job.LastCall,
			&job.Priority, &job.UserID, &job.Active,
		); err != nil {
			log.Warn().Err(err).Msg("Failed to scan cron job")
			continue
		}
		jobs = append(jobs, job)
	}

	return jobs, nil
}

// executeJob executes a single job
func (s *Scheduler) executeJob(ctx context.Context, job CronJob) {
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
		execError = handler(ctx, &job)
	} else {
		log.Warn().
			Str("handler", handlerKey).
			Msg("No handler registered for cron job")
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

	// Update job state
	if err := s.updateJobState(ctx, &job); err != nil {
		log.Error().Err(err).Int64("id", job.ID).Msg("Failed to update job state")
	}
}

// updateJobState updates the job after execution
func (s *Scheduler) updateJobState(ctx context.Context, job *CronJob) error {
	now := time.Now().UTC() // timestamp columns hold UTC, as in the reference
	nextCall := s.calculateNextCall(job, now)

	// Decrease numbercall if not unlimited
	var newNumberCall int
	if job.NumberCall > 0 {
		newNumberCall = job.NumberCall - 1
	} else {
		newNumberCall = job.NumberCall // Keep -1 for unlimited
	}

	// Deactivate if numbercall reached 0
	active := newNumberCall != 0

	_, err := s.dbPool.Exec(ctx, `
		UPDATE ir_cron
		SET lastcall = $1, nextcall = $2, numbercall = $3, active = $4, write_date = NOW()
		WHERE id = $5
	`, now, nextCall, newNumberCall, active, job.ID)

	return err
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
		       COALESCE(doall, FALSE), nextcall, lastcall, COALESCE(priority, 10),
		       user_id, active
		FROM ir_cron
		WHERE id = $1
	`, id).Scan(
		&job.ID, &job.Name, &job.ModelName, &job.Code,
		&job.CronExpression, &job.IntervalNumber, &job.IntervalType,
		&job.NumberCall, &job.DoAll, &job.NextCall, &job.LastCall,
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
		       COALESCE(doall, FALSE), nextcall, lastcall, COALESCE(priority, 10),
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
			&job.NumberCall, &job.DoAll, &job.NextCall, &job.LastCall,
			&job.Priority, &job.UserID, &job.Active,
		); err != nil {
			continue
		}
		jobs = append(jobs, job)
	}

	return jobs, nil
}

// TriggerJob manually triggers a job execution
func (s *Scheduler) TriggerJob(ctx context.Context, id int64) error {
	job, err := s.GetJob(ctx, id)
	if err != nil {
		return err
	}

	s.executeJob(ctx, *job)
	return nil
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
