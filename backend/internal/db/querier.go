package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is the subset of database access used by the module-lifecycle
// stack. Both *Pool (which hands out short-lived transactions) and pgx.Tx
// (a single real transaction, whose Begin returns a savepoint-backed pseudo
// transaction) satisfy it, so lifecycle code can run each statement either
// on the pool or inside one caller-controlled transaction.
type Querier interface {
	Exec(ctx context.Context, sql string, arguments ...interface{}) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, arguments ...interface{}) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, arguments ...interface{}) pgx.Row

	// Begin starts a transaction. On a *Pool it starts a real transaction;
	// on an already-open pgx.Tx it starts a savepoint-backed pseudo
	// transaction scoped to the same connection.
	Begin(ctx context.Context) (pgx.Tx, error)
}
