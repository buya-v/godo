package models

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

// RegisterMethods registers general model methods
func RegisterMethods(dbPool *db.Pool, reg *registry.Registry) error {
	methodRegistry := registry.GetMethodRegistry()

	// Register methods for sale.order
	if reg.Exists("sale.order") {
		methodRegistry.Register("sale.order", "action_confirm", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			// action_confirm implementation
			// Set state to 'sale' (confirmed)
			if len(ids) == 0 {
				return nil, nil
			}

			values := map[string]interface{}{
				"state": "sale",
			}

			err := operations.Write(ctx, dbPool, reg, nil, nil, "sale.order", "sale_order", ids, values)
			if err != nil {
				return nil, fmt.Errorf("failed to confirm sale orders: %w", err)
			}

			return true, nil
		})

		methodRegistry.Register("sale.order", "action_cancel", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			// action_cancel implementation
			if len(ids) == 0 {
				return nil, nil
			}

			values := map[string]interface{}{
				"state": "cancel",
			}

			err := operations.Write(ctx, dbPool, reg, nil, nil, "sale.order", "sale_order", ids, values)
			if err != nil {
				return nil, fmt.Errorf("failed to cancel sale orders: %w", err)
			}

			return true, nil
		})
	}

	return nil
}
