package testutil

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// TestContext provides isolated test context with transaction-based DB isolation
// and a dedicated registry. Each test gets its own transaction that is rolled back
// at the end, ensuring complete isolation between parallel tests.
type TestContext struct {
	t        *testing.T
	pool     *db.Pool
	tx       pgx.Tx
	txPool   *TxPool
	registry *registry.Registry
	ctx      context.Context
	cancel   context.CancelFunc
	cleaned  bool
	mu       sync.Mutex
}

// testIDCounter provides unique IDs for parallel test data
var testIDCounter int64

// UniqueID returns a unique ID for test data that won't conflict with parallel tests
func UniqueID() int64 {
	return atomic.AddInt64(&testIDCounter, 1)
}

// UniqueName returns a unique name for test data
func UniqueName(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, UniqueID())
}

// NewTestContext creates a new isolated test context with:
// - A transaction that will be rolled back at test end (DB isolation)
// - A fresh registry (model isolation)
// - Unique ID generation for test data
func NewTestContext(t *testing.T) *TestContext {
	t.Helper()

	// Get the shared pool (migrations already run)
	pool := getSharedPool(t)

	ctx, cancel := context.WithCancel(context.Background())

	// Start a transaction for this test
	tx, err := pool.Begin(ctx)
	if err != nil {
		cancel()
		t.Fatalf("Failed to begin test transaction: %v", err)
	}

	// Create transaction-wrapped pool
	txPool := &TxPool{tx: tx, pool: pool, ctx: ctx}

	// Create isolated registry
	reg := registry.NewRegistry()

	tc := &TestContext{
		t:        t,
		pool:     pool,
		tx:       tx,
		txPool:   txPool,
		registry: reg,
		ctx:      ctx,
		cancel:   cancel,
	}

	// Register cleanup
	t.Cleanup(func() {
		tc.Cleanup()
	})

	return tc
}

// Pool returns the transaction-wrapped pool for database operations.
// All operations through this pool are isolated to this test's transaction.
func (tc *TestContext) Pool() *TxPool {
	return tc.txPool
}

// Registry returns the test-scoped registry.
// This registry is isolated from other tests.
func (tc *TestContext) Registry() *registry.Registry {
	return tc.registry
}

// Context returns the test context
func (tc *TestContext) Context() context.Context {
	return tc.ctx
}

// Cleanup rolls back the transaction and cleans up resources.
// Called automatically via t.Cleanup(), but can be called manually if needed.
func (tc *TestContext) Cleanup() {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	if tc.cleaned {
		return
	}
	tc.cleaned = true

	// Rollback the transaction - this undoes all DB changes from the test
	if tc.tx != nil {
		if err := tc.tx.Rollback(tc.ctx); err != nil {
			// Ignore error if already rolled back or closed
			if err != pgx.ErrTxClosed {
				tc.t.Logf("Warning: failed to rollback test transaction: %v", err)
			}
		}
	}

	// Cancel context
	if tc.cancel != nil {
		tc.cancel()
	}

	// Clear the registry
	if tc.registry != nil {
		tc.registry.Clear()
	}
}

// TxPool wraps a transaction to provide the same interface as db.Pool.
// This allows tests to use their existing code without modification.
type TxPool struct {
	tx   pgx.Tx
	pool *db.Pool
	ctx  context.Context
}

// DB returns the underlying database pool
func (p *TxPool) DB() *db.Pool {
	return p.pool
}

// Exec executes a query within the transaction
func (p *TxPool) Exec(ctx context.Context, sql string, arguments ...interface{}) (pgconn.CommandTag, error) {
	return p.tx.Exec(ctx, sql, arguments...)
}

// Query executes a query within the transaction
func (p *TxPool) Query(ctx context.Context, sql string, arguments ...interface{}) (pgx.Rows, error) {
	return p.tx.Query(ctx, sql, arguments...)
}

// QueryRow executes a query that returns a single row within the transaction
func (p *TxPool) QueryRow(ctx context.Context, sql string, arguments ...interface{}) pgx.Row {
	return p.tx.QueryRow(ctx, sql, arguments...)
}

// Begin creates a savepoint within the transaction (nested transaction)
func (p *TxPool) Begin(ctx context.Context) (pgx.Tx, error) {
	return p.tx.Begin(ctx)
}

// Close is a no-op for transaction pool (cleanup happens via rollback)
func (p *TxPool) Close() {
	// No-op - transaction is rolled back by TestContext.Cleanup()
}

// sharedPool is the connection pool shared across all tests.
// Migrations are run once when this is initialized.
var sharedPool *db.Pool
var sharedPoolOnce sync.Once
var sharedPoolErr error

// getSharedPool returns the shared pool, initializing it if needed.
// The pool has migrations already applied.
func getSharedPool(t *testing.T) *db.Pool {
	t.Helper()

	sharedPoolOnce.Do(func() {
		pool, err := newTestDBPool(20)
		if err != nil {
			sharedPoolErr = fmt.Errorf("create shared test database pool: %w", err)
			return
		}
		ctx := context.Background()

		// Run migrations once
		if err := runMigrations(ctx, pool); err != nil {
			pool.Close()
			sharedPoolErr = fmt.Errorf("run shared test database migrations: %w", err)
			return
		}

		sharedPool = pool
	})
	if sharedPoolErr != nil {
		handleTestDBUnavailable(t, sharedPoolErr)
	}
	if sharedPool == nil {
		t.Fatal("Shared test database initialization completed without a pool")
	}

	return sharedPool
}

// Ensure TxPool implements the minimal interface needed by most tests
var _ interface {
	Exec(ctx context.Context, sql string, arguments ...interface{}) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, arguments ...interface{}) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, arguments ...interface{}) pgx.Row
} = (*TxPool)(nil)
