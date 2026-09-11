package models

import (
	"context"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
)

// poolFor returns the pool a compute function or model method should query:
// the environment's, when the caller put one there, else fallback -- the pool
// captured when the function was registered.
//
// A JSON-RPC call runs in one transaction and puts the transaction-bound pool
// in the environment. These functions are registered once at startup and
// captured the root pool, so inside that transaction they read only committed
// rows: sale.order.amount_untaxed summed its lines before the call's own new
// lines existed, and a new order stored totals of 0.
func poolFor(ctx context.Context, fallback *db.Pool) *db.Pool {
	if e, ok := env.FromContext(ctx); ok && e != nil {
		if pool, ok := e.DB().(*db.Pool); ok && pool != nil {
			return pool
		}
	}
	return fallback
}
