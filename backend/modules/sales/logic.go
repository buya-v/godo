package sales

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	reg := computed.GetMethodRegistry()
	reg.Register("sale.order.line", "price_subtotal", computeOrderLineSubtotal)
	reg.Register("sale.order.line", "price_tax", computeOrderLineTax)
	reg.Register("sale.order.line", "price_total", computeOrderLineTotal)
	reg.Register("sale.order", "amount_untaxed", computeOrderAmountUntaxed)
	reg.Register("sale.order", "amount_tax", computeOrderAmountTax)
	reg.Register("sale.order", "amount_total", computeOrderAmountTotal)
	reg.Register("sale.order", "validity_date", computeOrderValidityDate)
}

// computeOrderValidityDate mirrors sale.order._compute_validity_date: the
// expiration is the current date plus the company's quotation_validity_days,
// and NULL when the company configures no positive validity. The reference
// leaves the field writable (readonly=False) so a user can override the
// computed default; godo's recompute only runs when company_id changes, so an
// explicit write survives. `fields.Date.context_today` is the user's date in
// the reference; godo has no request timezone context, so UTC stands in.
func computeOrderValidityDate(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	companyID := int64(recordFloat(record, "company_id"))
	if companyID == 0 {
		return nil, nil
	}
	pool, err := orderPool(ctx)
	if err != nil {
		return nil, err
	}
	var days int
	err = pool.QueryRow(ctx, "SELECT quotation_validity_days FROM res_company WHERE id = $1", companyID).Scan(&days)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if days <= 0 {
		return nil, nil
	}
	return time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, days), nil
}

// recordFloat reads a numeric field out of a recompute record. Postgres NUMERIC
// columns arrive as pgtype.Numeric; test tables declared FLOAT arrive as
// float64. A missing or nil field reads as 0.
func recordFloat(record map[string]interface{}, key string) float64 {
	v, ok := record[key]
	if !ok || v == nil {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int64:
		return float64(val)
	case int32:
		return float64(val)
	case pgtype.Numeric:
		f, err := val.Float64Value()
		if err != nil {
			return 0
		}
		return f.Float64
	default:
		return 0
	}
}

// computeOrderLineSubtotal mirrors sale.order.line._compute_amount for a line
// with no taxes: qty * price_unit * (1 - discount/100).
func computeOrderLineSubtotal(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	qty := recordFloat(record, "product_uom_qty")
	price := recordFloat(record, "price_unit")
	discount := recordFloat(record, "discount")
	return qty * price * (1 - discount/100), nil
}

// computeOrderLineTax is always 0. The reference's price_tax is the sum of the
// line's taxes, but godo has no account.tax model, so there is nothing to sum.
// The absent tax model is a recorded gap; returning 0 matches a reference line
// with no taxes and invents nothing.
func computeOrderLineTax(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	return 0.0, nil
}

// computeOrderLineTotal mirrors price_total = price_subtotal + price_tax.
func computeOrderLineTotal(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	subtotal := recordFloat(record, "price_subtotal")
	tax := recordFloat(record, "price_tax")
	return subtotal + tax, nil
}

// orderPool resolves the database pool from the recompute context's environment.
func orderPool(ctx context.Context) (*db.Pool, error) {
	e, ok := env.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("environment not found in context")
	}
	pool, ok := e.DB().(*db.Pool)
	if !ok {
		return nil, fmt.Errorf("invalid db pool in environment")
	}
	return pool, nil
}

func computeOrderAmountUntaxed(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	pool, err := orderPool(ctx)
	if err != nil {
		return 0.0, err
	}
	// amount_untaxed is the sum of its lines' untaxed subtotals.
	var total float64
	err = pool.QueryRow(ctx, "SELECT COALESCE(SUM(price_subtotal), 0) FROM sale_order_line WHERE order_id = $1", recordID).Scan(&total)
	if err != nil {
		return 0.0, err
	}
	return total, nil
}

func computeOrderAmountTax(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	pool, err := orderPool(ctx)
	if err != nil {
		return 0.0, err
	}
	// Sum of line taxes; every line is 0 because godo has no tax model.
	var tax float64
	err = pool.QueryRow(ctx, "SELECT COALESCE(SUM(price_tax), 0) FROM sale_order_line WHERE order_id = $1", recordID).Scan(&tax)
	if err != nil {
		return 0.0, err
	}
	return tax, nil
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
