package rest

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"

	"github.com/rs/zerolog/log"
)

// runInTransaction runs one REST model call as a single database transaction,
// mirroring the JSON-RPC call path (ORM-010). Everything the call touches joins
// the transaction:
//
//   - the ORM operations, the recompute manager and the constraint validator
//     receive tx.Pool();
//   - env.WithDB rebinds the request environment to that pool, so computed
//     fields and model methods reached through the context (which receive no
//     pool argument) read and write inside the transaction instead of on a
//     second connection;
//   - cache evictions and the security reload are collected on the context and
//     run only after Commit (operations.AfterCommit); on their own connections
//     they would re-cache the pre-commit rows.
//
// A failure or panic rolls the whole call back. The panic keeps propagating so
// gin's recovery middleware still reports it, but the transaction is closed on
// the way out rather than leaking its connection.
func (r *Router) runInTransaction(ctx context.Context, fn func(ctx context.Context, pool *db.Pool) error) error {
	tx, err := r.dbPool.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		if rbErr := tx.Rollback(); rbErr != nil {
			log.Error().Err(rbErr).Msg("failed to roll back REST call transaction")
		}
	}()

	txCtx, effects := operations.WithAfterCommit(ctx)
	txPool := tx.Pool()
	if envObj, ok := env.FromContext(txCtx); ok && envObj != nil {
		txCtx = env.WithEnv(txCtx, envObj.WithDB(txPool))
	}

	if err := fn(txCtx, txPool); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	committed = true
	effects.Run(ctx)
	return nil
}
