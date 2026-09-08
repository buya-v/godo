package db

import (
	"testing"
)

// TestDropSavepointsFrom verifies that removing a savepoint from the stack
// also discards any savepoints created after it (the LIFO discipline used by
// ROLLBACK TO / RELEASE SAVEPOINT).
func TestDropSavepointsFrom(t *testing.T) {
	tx := &Transaction{
		savepoints: []*Savepoint{
			{name: "sp_0"},
			{name: "sp_1"},
			{name: "sp_2"},
		},
	}

	// Removing the top savepoint drops only it.
	tx.dropSavepointsFrom("sp_2")
	if len(tx.savepoints) != 2 {
		t.Fatalf("expected 2 savepoints after dropping sp_2, got %d", len(tx.savepoints))
	}

	// Removing a middle savepoint drops it and anything after it.
	tx.dropSavepointsFrom("sp_0")
	if len(tx.savepoints) != 0 {
		t.Fatalf("expected 0 savepoints after dropping sp_0, got %d", len(tx.savepoints))
	}

	// Removing an unknown savepoint is a no-op.
	tx.dropSavepointsFrom("does_not_exist")
	if len(tx.savepoints) != 0 {
		t.Fatalf("expected 0 savepoints after dropping unknown, got %d", len(tx.savepoints))
	}
}
