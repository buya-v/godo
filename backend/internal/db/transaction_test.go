package db_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
)

// TestBeginTxAndCommit tests the BeginTx wrapper and Commit
func TestBeginTxAndCommit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login := uniqueLogin("begintx_commit")

	// Start transaction using BeginTx
	tx, err := pool.BeginTx(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}

	// Insert using Transaction.Exec
	_, err = tx.Exec(`
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "BeginTx Test", login, login+"@test.com", true)
	if err != nil {
		tx.Rollback()
		t.Fatalf("Failed to insert in transaction: %v", err)
	}

	// Commit transaction
	err = tx.Commit()
	if err != nil {
		t.Fatalf("Failed to commit transaction: %v", err)
	}

	// Verify record was committed
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check record: %v", err)
	}

	if count != 1 {
		t.Errorf("Expected 1 record after commit, got %d", count)
	}
}

// TestBeginTxAndRollback tests the BeginTx wrapper and Rollback
func TestBeginTxAndRollback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login := uniqueLogin("begintx_rollback")

	// Start transaction using BeginTx
	tx, err := pool.BeginTx(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}

	// Insert using Transaction.Exec
	_, err = tx.Exec(`
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "BeginTx Rollback Test", login, login+"@test.com", true)
	if err != nil {
		tx.Rollback()
		t.Fatalf("Failed to insert in transaction: %v", err)
	}

	// Rollback transaction
	err = tx.Rollback()
	if err != nil {
		t.Fatalf("Failed to rollback transaction: %v", err)
	}

	// Verify record was not committed
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check record: %v", err)
	}

	if count != 0 {
		t.Error("Record should not exist after rollback")
	}
}

// TestTransactionQuery tests Transaction.Query
func TestTransactionQuery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Start transaction
	tx, err := pool.BeginTx(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}
	defer tx.Rollback()

	// Use Query to get rows
	rows, err := tx.Query("SELECT id, name FROM res_users WHERE active = $1 LIMIT 5", true)
	if err != nil {
		t.Fatalf("Failed to query in transaction: %v", err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			t.Errorf("Failed to scan row: %v", err)
		}
		count++
	}

	if err := rows.Err(); err != nil {
		t.Errorf("Rows error: %v", err)
	}

	// Just verify query executed successfully
	t.Logf("Found %d active users", count)
}

// TestTransactionQueryRow tests Transaction.QueryRow
func TestTransactionQueryRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Start transaction
	tx, err := pool.BeginTx(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}
	defer tx.Rollback()

	// Use QueryRow to get a single value
	var count int
	row := tx.QueryRow("SELECT COUNT(*) FROM res_users")
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Failed to scan row: %v", err)
	}

	t.Logf("Total users count: %d", count)
}

// TestSavepointCommit tests savepoint creation and release
func TestSavepointCommit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login1 := uniqueLogin("savepoint_commit1")
	login2 := uniqueLogin("savepoint_commit2")

	// Start transaction
	tx, err := pool.BeginTx(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}
	defer tx.Rollback()

	// Insert first record
	_, err = tx.Exec(`
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Savepoint User 1", login1, login1+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to insert first record: %v", err)
	}

	// Create savepoint
	sp, err := tx.Savepoint()
	if err != nil {
		t.Fatalf("Failed to create savepoint: %v", err)
	}

	// Insert second record
	_, err = tx.Exec(`
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Savepoint User 2", login2, login2+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to insert second record: %v", err)
	}

	// Release savepoint (keep both records)
	err = sp.Release()
	if err != nil {
		t.Fatalf("Failed to release savepoint: %v", err)
	}

	// Commit transaction
	err = tx.Commit()
	if err != nil {
		t.Fatalf("Failed to commit: %v", err)
	}

	// Verify both records exist
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login IN ($1, $2)", login1, login2).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check records: %v", err)
	}

	if count != 2 {
		t.Errorf("Expected 2 records after savepoint release and commit, got %d", count)
	}
}

// TestSavepointRollback tests savepoint rollback
func TestSavepointRollback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login1 := uniqueLogin("savepoint_rollback1")
	login2 := uniqueLogin("savepoint_rollback2")

	// Start transaction
	tx, err := pool.BeginTx(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}
	defer tx.Rollback()

	// Insert first record
	_, err = tx.Exec(`
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Savepoint Rollback User 1", login1, login1+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to insert first record: %v", err)
	}

	// Create savepoint
	sp, err := tx.Savepoint()
	if err != nil {
		t.Fatalf("Failed to create savepoint: %v", err)
	}

	// Insert second record
	_, err = tx.Exec(`
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Savepoint Rollback User 2", login2, login2+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to insert second record: %v", err)
	}

	// Rollback to savepoint (undo second insert)
	err = sp.Rollback()
	if err != nil {
		t.Fatalf("Failed to rollback savepoint: %v", err)
	}

	// Commit transaction (should only have first record)
	err = tx.Commit()
	if err != nil {
		t.Fatalf("Failed to commit: %v", err)
	}

	// Verify only first record exists
	var count1, count2 int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login1).Scan(&count1)
	if err != nil {
		t.Fatalf("Failed to check first record: %v", err)
	}

	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login2).Scan(&count2)
	if err != nil {
		t.Fatalf("Failed to check second record: %v", err)
	}

	if count1 != 1 {
		t.Errorf("Expected first record to exist after savepoint rollback, got count %d", count1)
	}

	if count2 != 0 {
		t.Errorf("Expected second record to be rolled back, got count %d", count2)
	}
}

func TestNestedSavepointsUseDistinctNames(t *testing.T) {
	t.Parallel()
	tx, err := testutil.SharedTestDB(t).BeginTx(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	outer, err := tx.Savepoint()
	if err != nil {
		t.Fatal(err)
	}
	inner, err := tx.Savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := inner.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := outer.Release(); err != nil {
		t.Fatal(err)
	}
}

// TestPoolStats tests pool statistics
func TestPoolStats(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	stats := pool.Stats()
	if stats == nil {
		t.Fatal("Expected non-nil stats")
	}

	// Stats should show some reasonable values
	t.Logf("Pool stats - Total: %d, Idle: %d, InUse: %d",
		stats.TotalConns(), stats.IdleConns(), stats.AcquiredConns())

	if stats.MaxConns() <= 0 {
		t.Errorf("Expected positive max conns, got %d", stats.MaxConns())
	}
}

// TestGetRead tests GetRead method (falls back to main pool when no replica)
func TestGetRead(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// GetRead should work even without read replica configured
	conn, err := pool.GetRead(ctx)
	if err != nil {
		t.Fatalf("Failed to get read connection: %v", err)
	}
	defer conn.Release()

	// Verify connection works
	var count int
	err = conn.QueryRow(ctx, "SELECT COUNT(*) FROM res_users").Scan(&count)
	if err != nil {
		t.Errorf("Failed to query with read connection: %v", err)
	}
}

// TestGet tests Get method
func TestGet(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	conn, err := pool.Get(ctx)
	if err != nil {
		t.Fatalf("Failed to get connection: %v", err)
	}
	defer conn.Release()

	// Verify connection works
	var count int
	err = conn.QueryRow(ctx, "SELECT COUNT(*) FROM res_users").Scan(&count)
	if err != nil {
		t.Errorf("Failed to query with connection: %v", err)
	}
}

// TestPoolExec tests Pool.Exec method directly
func TestPoolExec(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login := uniqueLogin("pool_exec")

	// Use Pool.Exec directly
	tag, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Pool Exec Test", login, login+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to exec: %v", err)
	}

	if tag.RowsAffected() != 1 {
		t.Errorf("Expected 1 row affected, got %d", tag.RowsAffected())
	}

	// Cleanup
	_, _ = pool.Exec(ctx, "DELETE FROM res_users WHERE login = $1", login)
}

// TestPoolQuery tests Pool.Query method directly
func TestPoolQuery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	rows, err := pool.Query(ctx, "SELECT id, name FROM res_users LIMIT 3")
	if err != nil {
		t.Fatalf("Failed to query: %v", err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			t.Errorf("Failed to scan: %v", err)
		}
		count++
	}

	if err := rows.Err(); err != nil {
		t.Errorf("Rows error: %v", err)
	}

	t.Logf("Query returned %d rows", count)
}

// TestNestedSavepoints tests multiple savepoints
func TestNestedSavepoints(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login1 := uniqueLogin("nested_sp1")
	login2 := uniqueLogin("nested_sp2")
	login3 := uniqueLogin("nested_sp3")

	// Start transaction
	tx, err := pool.BeginTx(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}
	defer tx.Rollback()

	// Insert first record
	_, err = tx.Exec(`
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Nested SP User 1", login1, login1+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to insert first record: %v", err)
	}

	// First savepoint
	sp1, err := tx.Savepoint()
	if err != nil {
		t.Fatalf("Failed to create first savepoint: %v", err)
	}

	// Insert second record
	_, err = tx.Exec(`
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Nested SP User 2", login2, login2+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to insert second record: %v", err)
	}

	// Second savepoint
	sp2, err := tx.Savepoint()
	if err != nil {
		t.Fatalf("Failed to create second savepoint: %v", err)
	}

	// Insert third record
	_, err = tx.Exec(`
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Nested SP User 3", login3, login3+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to insert third record: %v", err)
	}

	// Rollback to second savepoint (undo third insert)
	err = sp2.Rollback()
	if err != nil {
		t.Fatalf("Failed to rollback to second savepoint: %v", err)
	}

	// Release first savepoint (keep first and second records)
	err = sp1.Release()
	if err != nil {
		t.Fatalf("Failed to release first savepoint: %v", err)
	}

	// Commit
	err = tx.Commit()
	if err != nil {
		t.Fatalf("Failed to commit: %v", err)
	}

	// Verify first and second records exist, third doesn't
	var count1, count2, count3 int
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login1).Scan(&count1)
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login2).Scan(&count2)
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login3).Scan(&count3)

	if count1 != 1 {
		t.Errorf("Expected first record to exist, got count %d", count1)
	}
	if count2 != 1 {
		t.Errorf("Expected second record to exist, got count %d", count2)
	}
	if count3 != 0 {
		t.Errorf("Expected third record to not exist, got count %d", count3)
	}
}

// TestNestedTransactionBegin verifies that a transaction can start a nested
// transaction (implemented as a savepoint) that rolls back independently.
func TestNestedTransactionBegin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login1 := uniqueLogin("nested_begin1")
	login2 := uniqueLogin("nested_begin2")

	tx, err := pool.BeginTx(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Nested Begin User 1", login1, login1+"@test.com", true); err != nil {
		t.Fatalf("Failed to insert first record: %v", err)
	}

	nested, err := tx.Begin(ctx)
	if err != nil {
		t.Fatalf("Failed to begin nested transaction: %v", err)
	}

	if _, err := nested.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Nested Begin User 2", login2, login2+"@test.com", true); err != nil {
		t.Fatalf("Failed to insert nested record: %v", err)
	}

	// Roll back the nested transaction only.
	if err := nested.Rollback(ctx); err != nil {
		t.Fatalf("Failed to rollback nested transaction: %v", err)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("Failed to commit: %v", err)
	}

	var count1, count2 int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login1).Scan(&count1); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login2).Scan(&count2); err != nil {
		t.Fatal(err)
	}
	if count1 != 1 {
		t.Errorf("Expected outer record to exist, got %d", count1)
	}
	if count2 != 0 {
		t.Errorf("Expected nested record to be rolled back, got %d", count2)
	}
}

func TestIsRetryable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"serialization failure", &pgconn.PgError{Code: "40001"}, true},
		{"deadlock", &pgconn.PgError{Code: "40P01"}, true},
		{"unique violation", &pgconn.PgError{Code: "23505"}, false},
		{"nil", nil, false},
		{"plain error", fmt.Errorf("boom"), false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			if got := db.IsRetryable(tc.err); got != tc.want {
				t.Errorf("IsRetryable(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// TestRunInTransactionRetriesTransientError verifies that a serialization
// failure is retried and eventually commits once the callback succeeds.
func TestRunInTransactionRetriesTransientError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login := uniqueLogin("retry_transient")

	attempts := 0
	err := pool.RunInTransactionWithConfig(ctx, db.RetryConfig{MaxRetries: 3, Backoff: time.Millisecond}, func(tx *db.Transaction) error {
		attempts++
		if attempts < 3 {
			return &pgconn.PgError{Code: "40001", Message: "serialization failure"}
		}
		_, err := tx.Exec(`
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, "Retry User", login, login+"@test.com", true)
		return err
	})
	if err != nil {
		t.Fatalf("RunInTransactionWithConfig returned error: %v", err)
	}
	if attempts != 3 {
		t.Errorf("Expected 3 attempts, got %d", attempts)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("Expected committed row, got count %d", count)
	}
}

// TestRunInTransactionReturnsNonRetryableError verifies non-transient errors
// are not retried.
func TestRunInTransactionReturnsNonRetryableError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	attempts := 0
	err := pool.RunInTransactionWithConfig(ctx, db.RetryConfig{MaxRetries: 3, Backoff: time.Millisecond}, func(tx *db.Transaction) error {
		attempts++
		return fmt.Errorf("boom")
	})
	if err == nil {
		t.Fatal("Expected error, got nil")
	}
	if attempts != 1 {
		t.Errorf("Expected 1 attempt, got %d", attempts)
	}
}

// TestRunInTransactionSerializable verifies RunInTransaction honors a custom
// isolation level and commits normally.
func TestRunInTransactionSerializable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login := uniqueLogin("retry_serializable")
	err := pool.RunInTransactionWithConfig(ctx, db.RetryConfig{MaxRetries: 0, Isolation: pgx.Serializable}, func(tx *db.Transaction) error {
		_, err := tx.Exec(`
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, "Serializable User", login, login+"@test.com", true)
		return err
	})
	if err != nil {
		t.Fatalf("RunInTransactionWithConfig returned error: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("Expected committed row, got count %d", count)
	}
}

// BeginTx on a transaction-bound pool must nest inside the bound transaction.
// Opening an independent transaction there ran on a second connection: it
// could not see the outer transaction's rows, and waiting on one of them
// deadlocked the call against itself.
func TestBeginTxOnTransactionBoundPoolNests(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login := uniqueLogin("nested_begintx")
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO res_users (name, login, active) VALUES ('Committed', $1, TRUE) RETURNING id`, login).Scan(&id); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM res_users WHERE id = $1`, id) })

	outer, err := pool.BeginTx(ctx)
	if err != nil {
		t.Fatalf("begin outer: %v", err)
	}
	defer outer.Rollback()
	// The outer transaction now holds the row lock and an uncommitted value.
	if _, err := outer.Exec(`UPDATE res_users SET name = 'Outer' WHERE id = $1`, id); err != nil {
		t.Fatalf("update in outer: %v", err)
	}

	inner, err := outer.Pool().BeginTx(ctx)
	if err != nil {
		t.Fatalf("begin nested: %v", err)
	}
	// A nested transaction sees the outer transaction's uncommitted value...
	var seen string
	if err := inner.QueryRow(`SELECT name FROM res_users WHERE id = $1`, id).Scan(&seen); err != nil {
		t.Fatalf("read in nested: %v", err)
	}
	if seen != "Outer" {
		t.Fatalf("the nested transaction reads %q, want the outer transaction's %q", seen, "Outer")
	}
	// ...and can update the locked row without waiting; the lock timeout turns
	// a self-deadlock into a failure instead of a hang.
	if _, err := inner.Exec(`SET LOCAL lock_timeout = '2s'`); err != nil {
		t.Fatalf("set lock_timeout: %v", err)
	}
	if _, err := inner.Exec(`UPDATE res_users SET name = 'Inner' WHERE id = $1`, id); err != nil {
		t.Fatalf("nested update of the row the outer transaction holds: %v", err)
	}
	if err := inner.Rollback(); err != nil {
		t.Fatalf("rollback nested: %v", err)
	}

	// Rolling back the nested transaction undoes only its own work.
	var name string
	if err := outer.QueryRow(`SELECT name FROM res_users WHERE id = $1`, id).Scan(&name); err != nil {
		t.Fatalf("read after nested rollback: %v", err)
	}
	if name != "Outer" {
		t.Fatalf("after the nested rollback the row reads %q, want %q", name, "Outer")
	}
}
