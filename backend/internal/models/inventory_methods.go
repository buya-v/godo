package models

import (
	"context"
	"fmt"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

// registerInventoryMethods implements the smallest vertical slice of the
// stock.picking receipt workflow the reference exposes: confirming a transfer
// (action_confirm), assigning it (action_assign), and validating it
// (button_validate). Together they drive a receipt draft -> assigned -> done,
// write done stock moves, and update the on-hand quants. Only the incoming
// receipt path is modelled; reservations, backorders and returns are not.
func registerInventoryMethods(dbPool *db.Pool, reg *registry.Registry) {
	if reg == nil || !reg.Exists("stock.picking") {
		return
	}
	methodRegistry := registry.GetMethodRegistry()

	methodRegistry.Register("stock.picking", "action_confirm", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		pool := poolFor(ctx, dbPool)
		for _, id := range ids {
			if err := confirmPicking(ctx, pool, id); err != nil {
				return nil, err
			}
		}
		return true, nil
	})

	methodRegistry.Register("stock.picking", "action_assign", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		pool := poolFor(ctx, dbPool)
		for _, id := range ids {
			if err := assignPicking(ctx, pool, id); err != nil {
				return nil, err
			}
		}
		return true, nil
	})

	methodRegistry.Register("stock.picking", "button_validate", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		pool := poolFor(ctx, dbPool)
		for _, id := range ids {
			if err := validatePicking(ctx, pool, id); err != nil {
				return nil, err
			}
		}
		return true, nil
	})
}

func pickingRow(ctx context.Context, pool *db.Pool, id int64) (state string, companyID interface{}, err error) {
	err = pool.QueryRow(ctx, `SELECT state, company_id FROM stock_picking WHERE id = $1`, id).Scan(&state, &companyID)
	if err != nil {
		return "", nil, fmt.Errorf("stock.picking(%d) not found: %w", id, err)
	}
	return state, companyID, nil
}

// confirmPicking is the _action_confirm half of a receipt: the moves leave
// draft and, because there is nothing to reserve against, land in assigned so
// the transfer reads Ready. The reference reaches the same state because
// confirming leaves an unreserved move waiting on availability.
func confirmPicking(ctx context.Context, pool *db.Pool, id int64) error {
	state, _, err := pickingRow(ctx, pool, id)
	if err != nil {
		return err
	}
	if state == "done" || state == "cancel" {
		return &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: fmt.Sprintf("You cannot confirm a transfer in state '%s'.", state),
		}
	}
	now := time.Now().UTC()
	if _, err := pool.Exec(ctx,
		`UPDATE stock_move SET state = 'assigned', date = COALESCE(date, $2), write_date = $2
		 WHERE picking_id = $1 AND state NOT IN ('done', 'cancel')`, id, now); err != nil {
		return fmt.Errorf("confirm moves for picking %d: %w", id, err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE stock_picking SET state = 'assigned', write_date = $2 WHERE id = $1`, id, now); err != nil {
		return fmt.Errorf("confirm picking %d: %w", id, err)
	}
	return nil
}

// assignPicking is the reservation half. godo has no reservation engine, so it
// only marks already-confirmed moves assigned; a draft transfer is left alone,
// which is safe but not a full implementation of the reference's action_assign.
func assignPicking(ctx context.Context, pool *db.Pool, id int64) error {
	state, _, err := pickingRow(ctx, pool, id)
	if err != nil {
		return err
	}
	if state == "done" || state == "cancel" {
		return nil
	}
	now := time.Now().UTC()
	if _, err := pool.Exec(ctx,
		`UPDATE stock_move SET state = 'assigned', write_date = $2
		 WHERE picking_id = $1 AND state IN ('confirmed', 'waiting')`, id, now); err != nil {
		return fmt.Errorf("assign moves for picking %d: %w", id, err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE stock_picking SET state = 'assigned', write_date = $2
		 WHERE id = $1 AND state IN ('confirmed', 'waiting')`, id, now); err != nil {
		return fmt.Errorf("assign picking %d: %w", id, err)
	}
	return nil
}

// validatePicking is the reference's button_validate for a receipt with no
// backorder: every move is written with the quantity it actually moved (the
// demand when no explicit quantity was set), the source quant is decreased and
// the destination quant increased, and the transfer is marked done. Odoo does
// the same through _action_done.
func validatePicking(ctx context.Context, pool *db.Pool, id int64) error {
	state, companyID, err := pickingRow(ctx, pool, id)
	if err != nil {
		return err
	}
	if state == "done" {
		return nil
	}
	if state == "cancel" {
		return &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: "You cannot validate a cancelled transfer.",
		}
	}

	rows, err := pool.Query(ctx,
		`SELECT id, COALESCE(quantity, 0)::float8, COALESCE(product_uom_qty, 0)::float8,
		        product_id, location_id, location_dest_id
		 FROM stock_move WHERE picking_id = $1 ORDER BY id`, id)
	if err != nil {
		return fmt.Errorf("load moves for picking %d: %w", id, err)
	}
	type move struct {
		id, productID, srcID, destID int64
		quantity, demand             float64
	}
	var moves []move
	for rows.Next() {
		var m move
		if err := rows.Scan(&m.id, &m.quantity, &m.demand, &m.productID, &m.srcID, &m.destID); err != nil {
			rows.Close()
			return fmt.Errorf("scan move for picking %d: %w", id, err)
		}
		moves = append(moves, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read moves for picking %d: %w", id, err)
	}
	if len(moves) == 0 {
		return &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: "There is nothing to validate: the transfer has no moves.",
		}
	}

	now := time.Now().UTC()
	for _, m := range moves {
		qty := m.quantity
		if qty == 0 {
			qty = m.demand
		}
		if _, err := pool.Exec(ctx,
			`UPDATE stock_move SET state = 'done', quantity = $2, date = $3, write_date = $3 WHERE id = $1`,
			m.id, qty, now); err != nil {
			return fmt.Errorf("done move %d: %w", m.id, err)
		}
		if err := applyQuantDelta(ctx, pool, m.productID, m.srcID, -qty, companyID); err != nil {
			return err
		}
		if err := applyQuantDelta(ctx, pool, m.productID, m.destID, qty, companyID); err != nil {
			return err
		}
	}
	if _, err := pool.Exec(ctx,
		`UPDATE stock_picking SET state = 'done', date_done = $2, write_date = $2 WHERE id = $1`, id, now); err != nil {
		return fmt.Errorf("done picking %d: %w", id, err)
	}
	return nil
}

// applyQuantDelta adds delta to the on-hand quant for a product at a location,
// creating it on first use. (product_id, location_id) is unique, so a receipt
// of the same product and location accumulates instead of duplicating.
//
// Only internal and transit locations hold quants, as in the reference
// (stock.quant._update_available_quantity is bypassed for supplier, customer,
// inventory and view locations). Applying the source side of a receipt to the
// supplier location otherwise left a negative quant there.
func applyQuantDelta(ctx context.Context, pool *db.Pool, productID, locationID int64, delta float64, companyID interface{}) error {
	var usage string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(usage, '') FROM stock_location WHERE id = $1`, locationID).Scan(&usage); err != nil {
		return fmt.Errorf("read usage of location %d: %w", locationID, err)
	}
	if usage != "internal" && usage != "transit" {
		return nil
	}
	_, err := pool.Exec(ctx,
		`INSERT INTO stock_quant (product_id, location_id, quantity, reserved_quantity, company_id, create_date, write_date)
		 VALUES ($1, $2, $3, 0, $4, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		 ON CONFLICT (product_id, location_id)
		 DO UPDATE SET quantity = stock_quant.quantity + EXCLUDED.quantity, write_date = CURRENT_TIMESTAMP`,
		productID, locationID, delta, companyID)
	if err != nil {
		return fmt.Errorf("apply quant delta for product %d at location %d: %w", productID, locationID, err)
	}
	return nil
}
