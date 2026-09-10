package sales

import (
	"context"
	"fmt"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/env"
)

func init() {
	reg := computed.GetMethodRegistry()
	reg.Register("sale.order.line", "price_subtotal", computeOrderLineSubtotal)
	reg.Register("sale.order", "amount_untaxed", computeOrderAmountUntaxed)
	reg.Register("sale.order", "amount_tax", computeOrderAmountTax)
	reg.Register("sale.order", "amount_total", computeOrderAmountTotal)
}

func computeOrderLineSubtotal(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	var qty float64
	if v, ok := record["product_uom_qty"]; ok && v != nil {
		switch val := v.(type) {
		case float64:
			qty = val
		case int:
			qty = float64(val)
		case int64:
			qty = float64(val)
		}
	}

	var price float64
	if v, ok := record["price_unit"]; ok && v != nil {
		switch val := v.(type) {
		case float64:
			price = val
		case int:
			price = float64(val)
		case int64:
			price = float64(val)
		}
	}

	return qty * price, nil
}

func computeOrderAmountUntaxed(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	e, ok := env.FromContext(ctx)
	if !ok {
		return 0.0, fmt.Errorf("environment not found in context")
	}
	pool, ok := e.DB().(*db.Pool)
	if !ok {
		return 0.0, fmt.Errorf("invalid db pool in environment")
	}

	// Query sum of price_subtotal from lines
	var total float64
	err := pool.QueryRow(ctx, "SELECT COALESCE(SUM(price_subtotal), 0) FROM sale_order_line WHERE order_id = $1", recordID).Scan(&total)
	if err != nil {
		return 0.0, err
	}
	return total, nil
}

func computeOrderAmountTax(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	// Simple placeholder: 10% tax
	untaxed, err := computeOrderAmountUntaxed(ctx, recordID, record)
	if err != nil {
		return 0.0, err
	}
	return untaxed.(float64) * 0.10, nil
}

func computeOrderAmountTotal(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	untaxed, err := computeOrderAmountUntaxed(ctx, recordID, record)
	if err != nil {
		return 0.0, err
	}
	tax, err := computeOrderAmountTax(ctx, recordID, record)
	if err != nil {
		return 0.0, err
	}
	return untaxed.(float64) + tax.(float64), nil
}
