package db_test

import (
	"context"
	"fmt"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"godo/internal/testutil"
)

// dbTestCounter provides unique identifiers for test isolation
var dbTestCounter int64

// uniqueLogin generates a unique login for test isolation
func uniqueLogin(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&dbTestCounter, 1))
}

// TestTransactionRollback tests transaction rollback
func TestTransactionRollback(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Start transaction
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}
	defer tx.Rollback(ctx)

	// Insert a record in transaction
	_, err = tx.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Transaction Test", "trans_test", "trans@test.com", true)
	if err != nil {
		t.Fatalf("Failed to insert in transaction: %v", err)
	}

	// Rollback transaction
	err = tx.Rollback(ctx)
	if err != nil {
		t.Fatalf("Failed to rollback transaction: %v", err)
	}

	// Verify record was not committed
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = 'trans_test'").Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check record: %v", err)
	}

	if count != 0 {
		t.Error("Record should not exist after rollback")
	}
}

// TestTransactionCommit tests transaction commit
func TestTransactionCommit(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	login := uniqueLogin("commit_test")

	// Start transaction
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}

	// Insert a record in transaction
	_, err = tx.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Commit Test", login, login+"@test.com", true)
	if err != nil {
		tx.Rollback(ctx)
		t.Fatalf("Failed to insert in transaction: %v", err)
	}

	// Commit transaction
	err = tx.Commit(ctx)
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

// TestConnectionPool tests connection pool behavior
func TestConnectionPool(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Test multiple concurrent queries
	results := make(chan error, 10)
	for i := 0; i < 10; i++ {
		go func(id int) {
			var count int
			err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users").Scan(&count)
			results <- err
		}(i)
	}

	// Wait for all queries to complete
	for i := 0; i < 10; i++ {
		err := <-results
		if err != nil {
			t.Errorf("Concurrent query %d failed: %v", i, err)
		}
	}
}

// TestConnectionHealthCheck tests health check functionality
func TestConnectionHealthCheck(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := pool.HealthCheck(ctx)
	if err != nil {
		t.Fatalf("Health check failed: %v", err)
	}
}

// TestQueryWithTimeout tests query timeout
func TestQueryWithTimeout(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a context with very short timeout
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Nanosecond)
	defer cancel()

	// Wait a bit to ensure timeout
	time.Sleep(10 * time.Millisecond)

	// Query should fail due to timeout
	var count int
	err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users").Scan(&count)
	if err == nil {
		t.Error("Expected timeout error, got nil")
	}
}

// TestBatchInsertPerformance tests batch insert performance
func TestBatchInsertPerformance(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()

	// Start transaction for batch insert
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Failed to begin transaction: %v", err)
	}
	defer tx.Rollback(ctx)

	// Generate unique prefix for this test run
	prefix := uniqueLogin("batch")

	start := time.Now()

	// Insert 100 records with unique logins
	for i := 0; i < 100; i++ {
		login := fmt.Sprintf("%s_%d", prefix, i)
		_, err = tx.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, "Batch User "+strconv.Itoa(i), login, login+"@test.com", true)
		if err != nil {
			tx.Rollback(ctx)
			t.Fatalf("Failed to insert record %d: %v", i, err)
		}
	}

	elapsed := time.Since(start)
	t.Logf("Inserted 100 records in %v", elapsed)

	// Performance check: should complete in reasonable time (< 5 seconds)
	if elapsed > 5*time.Second {
		t.Errorf("Batch insert took too long: %v", elapsed)
	}

	tx.Rollback(ctx)
}

// TestConcurrentTransactions tests concurrent transaction handling
func TestConcurrentTransactions(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()

	// Generate unique prefix for this test run
	prefix := uniqueLogin("concurrent")

	// Start multiple concurrent transactions
	results := make(chan error, 5)
	for i := 0; i < 5; i++ {
		go func(id int) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				results <- err
				return
			}

			name := "Concurrent User " + strconv.Itoa(id)
			login := fmt.Sprintf("%s_%d", prefix, id)
			email := login + "@test.com"
			_, err = tx.Exec(ctx, `
				INSERT INTO res_users (name, login, email, active)
				VALUES ($1, $2, $3, $4)
			`, name, login, email, true)
			if err != nil {
				tx.Rollback(ctx)
				results <- err
				return
			}

			err = tx.Commit(ctx)
			results <- err
		}(i)
	}

	// Wait for all transactions to complete
	for i := 0; i < 5; i++ {
		err := <-results
		if err != nil {
			t.Errorf("Concurrent transaction %d failed: %v", i, err)
		}
	}
}

