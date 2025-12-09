package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Transaction represents a database transaction
type Transaction struct {
	tx      pgx.Tx
	ctx     context.Context
	pool    *Pool
	savepoints []*Savepoint
}

// BeginTx starts a new transaction
func (p *Pool) BeginTx(ctx context.Context) (*Transaction, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}

	return &Transaction{
		tx:      tx,
		ctx:     ctx,
		pool:    p,
		savepoints: make([]*Savepoint, 0),
	}, nil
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

// Savepoint creates a new savepoint
func (t *Transaction) Savepoint() (*Savepoint, error) {
	return NewSavepoint(t.ctx, t.tx, len(t.savepoints))
}

// Savepoint represents a database savepoint
type Savepoint struct {
	name string
	tx   pgx.Tx
	ctx  context.Context
}

// NewSavepoint creates a new savepoint
func NewSavepoint(ctx context.Context, tx pgx.Tx, count int) (*Savepoint, error) {
	name := fmt.Sprintf("sp_%d", count)
	
	_, err := tx.Exec(ctx, fmt.Sprintf("SAVEPOINT %s", name))
	if err != nil {
		return nil, fmt.Errorf("failed to create savepoint: %w", err)
	}

	return &Savepoint{
		name: name,
		tx:   tx,
		ctx:  ctx,
	}, nil
}

// Rollback rolls back to the savepoint
func (s *Savepoint) Rollback() error {
	_, err := s.tx.Exec(s.ctx, fmt.Sprintf("ROLLBACK TO SAVEPOINT %s", s.name))
	if err != nil {
		return fmt.Errorf("failed to rollback to savepoint: %w", err)
	}
	return nil
}

// Release releases the savepoint
func (s *Savepoint) Release() error {
	_, err := s.tx.Exec(s.ctx, fmt.Sprintf("RELEASE SAVEPOINT %s", s.name))
	if err != nil {
		return fmt.Errorf("failed to release savepoint: %w", err)
	}
	return nil
}

