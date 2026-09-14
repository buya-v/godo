package jsonrpc

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buya-v/godo/internal/cache"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// The reference retries a whole RPC call when it fails with a concurrency
// error, up to MAX_TRIES_ON_CONCURRENCY_FAILURE (5) times, with a randomised
// backoff (service.model.retrying). These tests drive the same path: a call
// that hits 55P03/40001/40P01 is rolled back and re-run from a fresh
// transaction, any other error surfaces at once, and after-commit effects run
// only for the attempt that commits.

func retryTestRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	reg := registry.NewRegistry()
	if err := reg.Register(registry.NewModel("res.users", "res_users", "Users", "", map[string]*registry.Field{
		"name":   registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"login":  registry.NewField("login", "char", "Login", true, false, true, "", "", "", "", nil),
		"active": registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatalf("register res.users: %v", err)
	}
	return reg
}

// retryEnvContext builds the request environment a JSON-RPC handler carries,
// optionally with a cache, so model methods that only receive a context can
// reach the transaction-bound pool the call installs.
func retryEnvContext(pool *db.Pool, cacheManager interface{}) context.Context {
	envObj := env.New(context.Background(), pool, 1).Sudo()
	if cacheManager != nil {
		envObj.SetCache(cacheManager)
	}
	return env.WithEnv(context.Background(), envObj)
}

func retryContextPool(ctx context.Context, fallback *db.Pool) *db.Pool {
	if envObj, ok := env.FromContext(ctx); ok && envObj != nil {
		if p, ok := envObj.DB().(*db.Pool); ok && p != nil {
			return p
		}
	}
	return fallback
}

// withRetrySleep replaces the package backoff so tests do not wait and can
// observe how often the retry loop paused.
func withRetrySleep(t *testing.T, fn func(time.Duration)) {
	t.Helper()
	previous := retrySleep
	retrySleep = fn
	t.Cleanup(func() { retrySleep = previous })
}

func zq7Cleanup(t *testing.T, pool *db.Pool) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE login LIKE 'ZQ7RETRY%'")
	})
}

// TestIntegration_ExecuteInTransactionRetriesLockNotAvailable pins the
// headline behaviour: a no_gap-style lock conflict (55P03) on the first two
// attempts is retried and the third attempt commits. Another transaction holds
// the row FOR UPDATE; the call draws it FOR UPDATE NOWAIT and records an
// attempt row inside its transaction, so the failed attempts leave no row and
// the committed attempt leaves exactly one.
func TestIntegration_ExecuteInTransactionRetriesLockNotAvailable(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := retryTestRegistry(t)
	zq7Cleanup(t, pool)

	stamp := time.Now().UnixNano()
	var seedID int64
	seedLogin := fmt.Sprintf("ZQ7RETRY_seed_%d", stamp)
	if err := pool.QueryRow(ctx, "INSERT INTO res_users (name, login, active) VALUES ('ZQ7 seed', $1, TRUE) RETURNING id", seedLogin).Scan(&seedID); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	// A second transaction holds the row the call tries to lock.
	blocker, err := pool.BeginTx(ctx)
	if err != nil {
		t.Fatalf("begin blocker: %v", err)
	}
	if _, err := blocker.Exec("SELECT id FROM res_users WHERE id=$1 FOR UPDATE", seedID); err != nil {
		_ = blocker.Rollback()
		t.Fatalf("lock row: %v", err)
	}
	released := false
	releaseBlocker := func() {
		if released {
			return
		}
		released = true
		if err := blocker.Rollback(); err != nil {
			t.Errorf("release blocker: %v", err)
		}
	}
	t.Cleanup(releaseBlocker)

	method := fmt.Sprintf("zq7_lock_retry_%d", stamp)
	markerLogin := fmt.Sprintf("ZQ7RETRY_marker_%d", stamp)
	attempts := 0
	registry.GetMethodRegistry().Register("res.users", method, func(mctx context.Context, _ []int64, _ []interface{}, _ map[string]interface{}) (interface{}, error) {
		attempts++
		txPool := retryContextPool(mctx, pool)
		var locked int64
		if err := txPool.QueryRow(mctx, "SELECT id FROM res_users WHERE id=$1 FOR UPDATE NOWAIT", seedID).Scan(&locked); err != nil {
			return nil, err
		}
		var id int64
		if err := txPool.QueryRow(mctx, "INSERT INTO res_users (name, login, active) VALUES ('ZQ7 retry', $1, TRUE) RETURNING id", markerLogin).Scan(&id); err != nil {
			return nil, err
		}
		return id, nil
	})

	sleeps := 0
	withRetrySleep(t, func(time.Duration) {
		sleeps++
		// Wait one retry with the lock still held, then release it so the
		// following attempt succeeds.
		if sleeps == 2 {
			releaseBlocker()
		}
	})

	result, err := executeInTransaction(retryEnvContext(pool, nil), pool, reg, nil, modelCall{Model: "res.users", Method: method})
	if err != nil {
		t.Fatalf("the retried call failed: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3 (two lock conflicts then a commit)", attempts)
	}
	if sleeps != 2 {
		t.Fatalf("retry sleeps = %d, want 2", sleeps)
	}
	var markerRows int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login=$1", markerLogin).Scan(&markerRows); err != nil {
		t.Fatalf("count committed attempts: %v", err)
	}
	if markerRows != 1 {
		t.Fatalf("committed attempt rows = %d, want exactly 1", markerRows)
	}
	var committedID int64
	if err := pool.QueryRow(ctx, "SELECT id FROM res_users WHERE login=$1", markerLogin).Scan(&committedID); err != nil {
		t.Fatalf("read committed attempt: %v", err)
	}
	if committedID != result.(int64) {
		t.Fatalf("result id %v is not the committed row %d", result, committedID)
	}
}

// TestIntegration_ExecuteInTransactionExhaustsRetriesOnDeadlock pins the
// retry budget: a call that keeps failing with 40P01 is attempted exactly five
// times, pauses four times, and returns the last error.
func TestIntegration_ExecuteInTransactionExhaustsRetriesOnDeadlock(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	reg := retryTestRegistry(t)

	method := fmt.Sprintf("zq7_deadlock_%d", time.Now().UnixNano())
	deadlock := &pgconn.PgError{Code: "40P01", Message: "deadlock detected"}
	attempts := 0
	registry.GetMethodRegistry().Register("res.users", method, func(context.Context, []int64, []interface{}, map[string]interface{}) (interface{}, error) {
		attempts++
		return nil, deadlock
	})

	sleeps := 0
	withRetrySleep(t, func(time.Duration) { sleeps++ })

	_, err := executeInTransaction(retryEnvContext(pool, nil), pool, reg, nil, modelCall{Model: "res.users", Method: method})
	if err == nil {
		t.Fatal("the always-deadlocking call succeeded")
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "40P01" {
		t.Fatalf("returned error = %v, want the 40P01 deadlock", err)
	}
	if attempts != maxTriesOnConcurrencyFailure {
		t.Fatalf("attempts = %d, want %d", attempts, maxTriesOnConcurrencyFailure)
	}
	if sleeps != maxTriesOnConcurrencyFailure-1 {
		t.Fatalf("retry sleeps = %d, want %d", sleeps, maxTriesOnConcurrencyFailure-1)
	}
}

// TestIntegration_ExecuteInTransactionDoesNotRetryOrdinaryErrors pins that an
// ordinary model failure is not retried and is returned unchanged.
func TestIntegration_ExecuteInTransactionDoesNotRetryOrdinaryErrors(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	reg := retryTestRegistry(t)

	method := fmt.Sprintf("zq7_ordinary_%d", time.Now().UnixNano())
	attempts := 0
	ordinary := fmt.Errorf("zq7 ordinary failure")
	registry.GetMethodRegistry().Register("res.users", method, func(context.Context, []int64, []interface{}, map[string]interface{}) (interface{}, error) {
		attempts++
		return nil, ordinary
	})

	sleeps := 0
	withRetrySleep(t, func(time.Duration) { sleeps++ })

	_, err := executeInTransaction(retryEnvContext(pool, nil), pool, reg, nil, modelCall{Model: "res.users", Method: method})
	if err == nil || err.Error() != ordinary.Error() {
		t.Fatalf("returned error = %v, want %v unchanged", err, ordinary)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1 (no retry for an ordinary error)", attempts)
	}
	if sleeps != 0 {
		t.Fatalf("retry sleeps = %d, want 0", sleeps)
	}
}

// TestIntegration_ExecuteInTransactionDoesNotRunFailedAttemptEffects pins that
// a rolled-back attempt does not run its collected after-commit effects. The
// first attempt writes a row -- scheduling a cache eviction -- then fails with
// 55P03; the retry commits without writing. The cached key must survive, so
// the failed attempt's eviction did not run.
func TestIntegration_ExecuteInTransactionDoesNotRunFailedAttemptEffects(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := retryTestRegistry(t)
	zq7Cleanup(t, pool)

	stamp := time.Now().UnixNano()
	var seedID int64
	if err := pool.QueryRow(ctx, "INSERT INTO res_users (name, login, active) VALUES ('ZQ7 effect', $1, TRUE) RETURNING id",
		fmt.Sprintf("ZQ7RETRY_effect_%d", stamp)).Scan(&seedID); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	memory := cache.NewMemoryCache(time.Minute)
	manager := cache.NewManager(memory, nil)
	key := fmt.Sprintf("res.users:record:%d", seedID)
	memory.Set(key, "cached", time.Minute)

	method := fmt.Sprintf("zq7_failed_effect_%d", stamp)
	attempts := 0
	registry.GetMethodRegistry().Register("res.users", method, func(mctx context.Context, _ []int64, _ []interface{}, _ map[string]interface{}) (interface{}, error) {
		attempts++
		if attempts == 1 {
			txPool := retryContextPool(mctx, pool)
			if err := operations.Write(mctx, txPool, reg, nil, nil, "res.users", "res_users", []int64{seedID},
				map[string]interface{}{"name": "ZQ7 written"}); err != nil {
				return nil, err
			}
			return nil, &pgconn.PgError{Code: "55P03", Message: "lock not available"}
		}
		return true, nil
	})

	withRetrySleep(t, func(time.Duration) {})
	if _, err := executeInTransaction(retryEnvContext(pool, manager), pool, reg, nil, modelCall{Model: "res.users", Method: method}); err != nil {
		t.Fatalf("call failed: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if _, ok := memory.Get(key); !ok {
		t.Fatalf("the failed attempt's after-commit effect ran: cache key %q was evicted", key)
	}
}

// The positive control: the attempt that commits does run its after-commit
// effects, so the assertion above is not passing because eviction never works.
func TestIntegration_ExecuteInTransactionRunsCommittedAttemptEffects(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := retryTestRegistry(t)
	zq7Cleanup(t, pool)

	stamp := time.Now().UnixNano()
	var seedID int64
	if err := pool.QueryRow(ctx, "INSERT INTO res_users (name, login, active) VALUES ('ZQ7 control', $1, TRUE) RETURNING id",
		fmt.Sprintf("ZQ7RETRY_control_%d", stamp)).Scan(&seedID); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	memory := cache.NewMemoryCache(time.Minute)
	manager := cache.NewManager(memory, nil)
	key := fmt.Sprintf("res.users:record:%d", seedID)
	memory.Set(key, "cached", time.Minute)

	method := fmt.Sprintf("zq7_committed_effect_%d", stamp)
	registry.GetMethodRegistry().Register("res.users", method, func(mctx context.Context, _ []int64, _ []interface{}, _ map[string]interface{}) (interface{}, error) {
		txPool := retryContextPool(mctx, pool)
		if err := operations.Write(mctx, txPool, reg, nil, nil, "res.users", "res_users", []int64{seedID},
			map[string]interface{}{"name": "ZQ7 written"}); err != nil {
			return nil, err
		}
		return true, nil
	})

	if _, err := executeInTransaction(retryEnvContext(pool, manager), pool, reg, nil, modelCall{Model: "res.users", Method: method}); err != nil {
		t.Fatalf("call failed: %v", err)
	}
	if _, ok := memory.Get(key); ok {
		t.Fatalf("the committed attempt's after-commit effect did not run: cache key %q survived", key)
	}
}
