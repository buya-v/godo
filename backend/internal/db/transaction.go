package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Transaction represents a database transaction
type Transaction struct {
	tx            pgx.Tx
	ctx           context.Context
	pool          *Pool
	savepoints    []*Savepoint
	nextSavepoint int
}

// BeginTx starts a new transaction with the default isolation level.
func (p *Pool) BeginTx(ctx context.Context) (*Transaction, error) {
	return p.BeginTxWithOptions(ctx, pgx.TxOptions{})
}

// BeginTxWithOptions starts a new transaction with the supplied options.
//
// On a transaction-bound pool (see WithTx) it starts a nested transaction -- a
// savepoint -- on the bound transaction instead, and opts cannot apply. Opening
// an independent transaction there would run on a second connection: it could
// not see the outer transaction's uncommitted rows, and waiting on a row the
// outer transaction had written would deadlock the call against itself.
func (p *Pool) BeginTxWithOptions(ctx context.Context, opts pgx.TxOptions) (*Transaction, error) {
	if p.tx != nil {
		nested, err := p.tx.Begin(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to begin nested transaction: %w", err)
		}
		return &Transaction{tx: nested, ctx: ctx, pool: p, savepoints: make([]*Savepoint, 0)}, nil
	}
	tx, err := p.pool.BeginTx(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}

	return &Transaction{
		tx:         tx,
		ctx:        ctx,
		pool:       p,
		savepoints: make([]*Savepoint, 0),
	}, nil
}

// Pool returns a view of the originating pool whose statements execute inside
// this transaction. It lets code written against *Pool -- notably the ORM
// operations -- participate in the caller's transaction.
func (t *Transaction) Pool() *Pool {
	return t.pool.WithTx(t.tx)
}

// Commit commits the transaction
func (t *Transaction) Commit() error {
	if err := t.tx.Commit(t.ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}

// Rollback rolls back the transaction
func (t *Transaction) Rollback() error {
	if err := t.tx.Rollback(t.ctx); err != nil {
		return fmt.Errorf("failed to rollback transaction: %w", err)
	}
	t.savepoints = nil
	return nil
}

// Exec executes a query within the transaction
func (t *Transaction) Exec(sql string, arguments ...interface{}) (pgconn.CommandTag, error) {
	return t.tx.Exec(t.ctx, sql, arguments...)
}

// Query executes a query that returns rows
func (t *Transaction) Query(sql string, arguments ...interface{}) (pgx.Rows, error) {
	return t.tx.Query(t.ctx, sql, arguments...)
}

// QueryRow executes a query that returns a single row
func (t *Transaction) QueryRow(sql string, arguments ...interface{}) pgx.Row {
	return t.tx.QueryRow(t.ctx, sql, arguments...)
}

// Begin starts a nested transaction. pgx implements nesting using an internal
// savepoint, which mirrors PostgreSQL's own nested-transaction semantics.
func (t *Transaction) Begin(ctx context.Context) (pgx.Tx, error) {
	return t.tx.Begin(ctx)
}

// Savepoint creates a new savepoint
func (t *Transaction) Savepoint() (*Savepoint, error) {
	sp, err := NewSavepoint(t.ctx, t.tx, t.nextSavepoint)
	if err != nil {
		return nil, err
	}
	sp.parent = t
	t.nextSavepoint++
	t.savepoints = append(t.savepoints, sp)
	return sp, nil
}

// dropSavepointsFrom removes the named savepoint and any savepoints created
// after it. It keeps the parent's stack consistent after a rollback/release.
func (t *Transaction) dropSavepointsFrom(name string) {
	for i := len(t.savepoints) - 1; i >= 0; i-- {
		if t.savepoints[i].name == name {
			t.savepoints = t.savepoints[:i]
			return
		}
	}
}

// Savepoint represents a database savepoint
type Savepoint struct {
	name   string
	tx     pgx.Tx
	ctx    context.Context
	parent *Transaction
}

// NewSavepoint creates a new savepoint
func NewSavepoint(ctx context.Context, tx pgx.Tx, count int) (*Savepoint, error) {
	name := fmt.Sprintf("sp_%d", count)
	quoted := pgx.Identifier{name}.Sanitize()

	if _, err := tx.Exec(ctx, fmt.Sprintf("SAVEPOINT %s", quoted)); err != nil {
		return nil, fmt.Errorf("failed to create savepoint: %w", err)
	}

	return &Savepoint{
		name: name,
		tx:   tx,
		ctx:  ctx,
	}, nil
}

// Rollback rolls back to the savepoint and discards any savepoints created
// after it from the parent transaction's stack.
func (s *Savepoint) Rollback() error {
	quoted := pgx.Identifier{s.name}.Sanitize()
	if _, err := s.tx.Exec(s.ctx, fmt.Sprintf("ROLLBACK TO SAVEPOINT %s", quoted)); err != nil {
		return fmt.Errorf("failed to rollback to savepoint: %w", err)
	}
	if s.parent != nil {
		s.parent.dropSavepointsFrom(s.name)
	}
	return nil
}

// Release releases the savepoint and removes it from the parent transaction's
// stack.
func (s *Savepoint) Release() error {
	quoted := pgx.Identifier{s.name}.Sanitize()
	if _, err := s.tx.Exec(s.ctx, fmt.Sprintf("RELEASE SAVEPOINT %s", quoted)); err != nil {
		return fmt.Errorf("failed to release savepoint: %w", err)
	}
	if s.parent != nil {
		s.parent.dropSavepointsFrom(s.name)
	}
	return nil
}

// RetryConfig controls transaction retry behavior.
type RetryConfig struct {
	// MaxRetries is the maximum number of retries after the initial attempt.
	MaxRetries int
	// Backoff is the delay between retry attempts.
	Backoff time.Duration
	// Isolation, when set, overrides the default isolation level for the
	// transaction. An empty value uses the server default.
	Isolation pgx.TxIsoLevel
}

// DefaultRetryConfig returns the default retry configuration.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries: 3,
		Backoff:    10 * time.Millisecond,
	}
}

// IsRetryable reports whether err is a transient transaction error that is
// safe to retry: serialization failure (40001) or deadlock (40P01).
func IsRetryable(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40001" || pgErr.Code == "40P01"
	}
	return false
}

// RunInTransaction runs fn inside a transaction, retrying transient errors
// (serialization failures and deadlocks) up to the default retry limit.
func (p *Pool) RunInTransaction(ctx context.Context, fn func(*Transaction) error) error {
	return p.RunInTransactionWithConfig(ctx, DefaultRetryConfig(), fn)
}

// RunInTransactionWithConfig runs fn inside a transaction, retrying transient
// errors (serialization failures and deadlocks) according to cfg. The callback
// is invoked once for the initial attempt and once per retry; it must not
// retain the *Transaction after returning.
func (p *Pool) RunInTransactionWithConfig(ctx context.Context, cfg RetryConfig, fn func(*Transaction) error) error {
	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	for attempt := 0; ; attempt++ {
		opts := pgx.TxOptions{}
		if cfg.Isolation != "" {
			opts.IsoLevel = cfg.Isolation
		}
		tx, err := p.BeginTxWithOptions(ctx, opts)
		if err != nil {
			return fmt.Errorf("failed to begin transaction: %w", err)
		}

		if err := fn(tx); err != nil {
			_ = tx.Rollback()
			if attempt < maxRetries && IsRetryable(err) {
				if !sleepRetry(ctx, cfg.Backoff) {
					return err
				}
				continue
			}
			return err
		}

		if err := tx.Commit(); err != nil {
			if attempt < maxRetries && IsRetryable(err) {
				if !sleepRetry(ctx, cfg.Backoff) {
					return err
				}
				continue
			}
			return fmt.Errorf("failed to commit transaction: %w", err)
		}

		return nil
	}
}

// sleepRetry blocks for d, honoring context cancellation. It reports false
// when the context is canceled or expired before the delay elapses.
func sleepRetry(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
