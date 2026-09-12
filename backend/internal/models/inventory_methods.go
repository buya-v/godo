package models

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/jackc/pgx/v5"
)

// registerInventoryMethods implements the smallest vertical slice of the
// stock.picking transfer workflow the reference exposes: confirming a transfer
// (action_confirm), assigning it (action_assign), cancelling it (action_cancel)
// and validating it (button_validate). Together they drive a receipt
// draft -> assigned -> done, write done stock moves, and update the on-hand
// quants.
//
// Outgoing transfers additionally reserve stock the way the reference does:
// action_confirm runs the availability check, so the source quant's
// reserved_quantity holds the part of the demand that can be met and the move
// reads assigned when wholly covered or partially_available when only part of
// it is. Validating a wholly reserved transfer consumes the reservation and the
// goods; a partially reserved transfer is left ready, as the reference leaves
// it while its backorder wizard is unanswered. Backorders, returns and the
// wizard itself are not modelled.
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

	methodRegistry.Register("stock.picking", "action_cancel", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		pool := poolFor(ctx, dbPool)
		for _, id := range ids {
			if err := cancelPicking(ctx, pool, id); err != nil {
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

// pickingTypeCode returns the operation type code for a picking, or "" when the
// picking has no type. It decides whether confirming the transfer reserves.
func pickingTypeCode(ctx context.Context, pool *db.Pool, id int64) (string, error) {
	var code string
	err := pool.QueryRow(ctx,
		`SELECT COALESCE(t.code, '') FROM stock_picking p
		 LEFT JOIN stock_picking_type t ON t.id = p.picking_type_id
		 WHERE p.id = $1`, id).Scan(&code)
	if err != nil {
		return "", fmt.Errorf("read type of picking %d: %w", id, err)
	}
	return code, nil
}

// confirmPicking is the _action_confirm half of a transfer. The moves leave
// draft and are assigned: incoming moves draw from a supplier location that
// needs no reservation, while outgoing and internal moves reserve their demand
// from the source's internal quants.
func confirmPicking(ctx context.Context, pool *db.Pool, id int64) error {
	state, companyID, err := pickingRow(ctx, pool, id)
	if err != nil {
		return err
	}
	if state == "done" || state == "cancel" {
		return &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: fmt.Sprintf("You cannot confirm a transfer in state '%s'.", state),
		}
	}
	code, err := pickingTypeCode(ctx, pool, id)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if _, err := pool.Exec(ctx,
		`UPDATE stock_move SET state = 'confirmed', date = COALESCE(date, $2), write_date = $2
		 WHERE picking_id = $1 AND state NOT IN ('done', 'cancel')`, id, now); err != nil {
		return fmt.Errorf("confirm moves for picking %d: %w", id, err)
	}
	if err := reservePicking(ctx, pool, id, code, companyID, now); err != nil {
		return err
	}
	return recomputePickingState(ctx, pool, id, now)
}

// assignPicking is the reservation half (Check Availability). It re-runs the
// same reservation confirm started, which is idempotent: the amount a move
// already holds is subtracted from its remaining demand, so assigning an
// already-ready transfer does not reserve twice.
func assignPicking(ctx context.Context, pool *db.Pool, id int64) error {
	state, companyID, err := pickingRow(ctx, pool, id)
	if err != nil {
		return err
	}
	if state == "done" || state == "cancel" {
		return nil
	}
	code, err := pickingTypeCode(ctx, pool, id)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if err := reservePicking(ctx, pool, id, code, companyID, now); err != nil {
		return err
	}
	return recomputePickingState(ctx, pool, id, now)
}

// reservePicking reproduces the reference's _action_assign for transfers that
// draw from internal stock. For each open move it reserves the available part of
// the demand on the source quant and records how much the move holds in
// `quantity`, so the move reads assigned when its demand is fully covered and
// partially_available when only part of it can be met. A move with nothing
// available stays confirmed. Incoming transfers reserve nothing and are marked
// assigned outright. Running it again reserves only the remaining demand.
func reservePicking(ctx context.Context, pool *db.Pool, id int64, code string, companyID interface{}, now time.Time) error {
	if code != "outgoing" && code != "internal" {
		if _, err := pool.Exec(ctx,
			`UPDATE stock_move SET state = 'assigned', write_date = $2
			 WHERE picking_id = $1 AND state IN ('confirmed', 'waiting')`, id, now); err != nil {
			return fmt.Errorf("assign moves for picking %d: %w", id, err)
		}
		return nil
	}

	rows, err := pool.Query(ctx,
		`SELECT id, product_id, location_id,
		        COALESCE(product_uom_qty, 0)::float8, COALESCE(quantity, 0)::float8
		 FROM stock_move
		 WHERE picking_id = $1 AND state IN ('confirmed', 'waiting', 'assigned', 'partially_available')
		 ORDER BY id`, id)
	if err != nil {
		return fmt.Errorf("load movable moves for picking %d: %w", id, err)
	}
	type move struct {
		id, productID, srcID int64
		demand, held         float64
	}
	var moves []move
	for rows.Next() {
		var m move
		if err := rows.Scan(&m.id, &m.productID, &m.srcID, &m.demand, &m.held); err != nil {
			rows.Close()
			return fmt.Errorf("scan movable move for picking %d: %w", id, err)
		}
		moves = append(moves, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read movable moves for picking %d: %w", id, err)
	}

	for _, m := range moves {
		want := m.demand - m.held
		if want < 0 {
			want = 0
		}
		available, err := availableQuantity(ctx, pool, m.productID, m.srcID)
		if err != nil {
			return err
		}
		reserve := want
		if reserve > available {
			reserve = available
		}
		if reserve > 0 {
			if err := addQuantReservation(ctx, pool, m.productID, m.srcID, reserve, companyID); err != nil {
				return err
			}
		}
		held := m.held + reserve
		state := "confirmed"
		switch {
		case m.demand <= 0 || held >= m.demand:
			state = "assigned"
		case held > 0:
			state = "partially_available"
		}
		if _, err := pool.Exec(ctx,
			`UPDATE stock_move SET quantity = $2, state = $3, write_date = $4 WHERE id = $1`,
			m.id, held, state, now); err != nil {
			return fmt.Errorf("reserve move %d: %w", m.id, err)
		}
	}
	return nil
}

// availableQuantity is the unreserved on-hand at a location. Only internal and
// transit locations hold reservable stock, mirroring applyQuantDelta. The quant
// row is locked for the rest of the call's transaction, so two reservations
// against the same stock cannot both read the same available amount.
func availableQuantity(ctx context.Context, pool *db.Pool, productID, locationID int64) (float64, error) {
	var usage string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(usage, '') FROM stock_location WHERE id = $1`, locationID).Scan(&usage); err != nil {
		return 0, fmt.Errorf("read usage of location %d: %w", locationID, err)
	}
	if usage != "internal" && usage != "transit" {
		return 0, nil
	}
	var available float64
	err := pool.QueryRow(ctx,
		`SELECT COALESCE(quantity, 0)::float8 - COALESCE(reserved_quantity, 0)::float8
		 FROM stock_quant WHERE product_id = $1 AND location_id = $2
		 FOR UPDATE`,
		productID, locationID).Scan(&available)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read available quantity for product %d at location %d: %w", productID, locationID, err)
	}
	return available, nil
}

// addQuantReservation adds to a quant's reserved_quantity, creating the quant
// on first reservation.
func addQuantReservation(ctx context.Context, pool *db.Pool, productID, locationID int64, amount float64, companyID interface{}) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO stock_quant (product_id, location_id, quantity, reserved_quantity, company_id, create_date, write_date)
		 VALUES ($1, $2, 0, $3, $4, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		 ON CONFLICT (product_id, location_id)
		 DO UPDATE SET reserved_quantity = stock_quant.reserved_quantity + EXCLUDED.reserved_quantity, write_date = CURRENT_TIMESTAMP`,
		productID, locationID, amount, companyID)
	if err != nil {
		return fmt.Errorf("reserve %v for product %d at location %d: %w", amount, productID, locationID, err)
	}
	return nil
}

// releaseQuantReservation frees the reservation a validated move held.
func releaseQuantReservation(ctx context.Context, pool *db.Pool, productID, locationID int64, amount float64) error {
	if _, err := pool.Exec(ctx,
		`UPDATE stock_quant SET reserved_quantity = GREATEST(reserved_quantity - $3, 0), write_date = CURRENT_TIMESTAMP
		 WHERE product_id = $1 AND location_id = $2`,
		productID, locationID, amount); err != nil {
		return fmt.Errorf("release reservation for product %d at location %d: %w", productID, locationID, err)
	}
	return nil
}

// recomputePickingState derives the transfer's state from its moves the way the
// reference does: done when nothing is open, assigned when any move is ready or
// partially available, confirmed while moves wait, and otherwise untouched.
func recomputePickingState(ctx context.Context, pool *db.Pool, id int64, now time.Time) error {
	var open, done, ready, waiting int
	if err := pool.QueryRow(ctx,
		`SELECT
		   COUNT(*) FILTER (WHERE state NOT IN ('done', 'cancel')),
		   COUNT(*) FILTER (WHERE state = 'done'),
		   COUNT(*) FILTER (WHERE state IN ('assigned', 'partially_available')),
		   COUNT(*) FILTER (WHERE state IN ('confirmed', 'waiting'))
		 FROM stock_move WHERE picking_id = $1`, id).Scan(&open, &done, &ready, &waiting); err != nil {
		return fmt.Errorf("summarise moves for picking %d: %w", id, err)
	}
	var state string
	switch {
	case open == 0 && done > 0:
		state = "done"
	case ready > 0:
		state = "assigned"
	case waiting > 0:
		state = "confirmed"
	default:
		return nil
	}
	if _, err := pool.Exec(ctx,
		`UPDATE stock_picking SET state = $2, write_date = $3
		 WHERE id = $1 AND state NOT IN ('done', 'cancel')`, id, state, now); err != nil {
		return fmt.Errorf("set picking %d state: %w", id, err)
	}
	return nil
}

// cancelPicking reproduces the reference's stock.picking.action_cancel, which
// cancels the transfer's moves through stock.move._action_cancel. A transfer
// with any done move is refused with UserError; otherwise the open moves are
// unreserved (_do_unreserve) and written cancel, and the transfer reads cancel
// once every move is cancel. Cancelling the same transfer twice is a no-op that
// still returns true.
func cancelPicking(ctx context.Context, pool *db.Pool, id int64) error {
	if _, _, err := pickingRow(ctx, pool, id); err != nil {
		return err
	}
	var done int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM stock_move WHERE picking_id = $1 AND state = 'done'`, id).Scan(&done); err != nil {
		return fmt.Errorf("check done moves of picking %d: %w", id, err)
	}
	if done > 0 {
		return &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: "You cannot cancel a stock move that has been set to 'Done'. Create a return in order to reverse the moves which took place.",
		}
	}
	if err := ReleasePickingReservations(ctx, pool, []int64{id}); err != nil {
		return err
	}
	now := time.Now().UTC()
	if _, err := pool.Exec(ctx,
		`UPDATE stock_move SET state = 'cancel', quantity = 0, write_date = $2
		 WHERE picking_id = $1 AND state <> 'cancel'`, id, now); err != nil {
		return fmt.Errorf("cancel moves of picking %d: %w", id, err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE stock_picking SET state = 'cancel', write_date = $2 WHERE id = $1`, id, now); err != nil {
		return fmt.Errorf("cancel picking %d: %w", id, err)
	}
	return nil
}

// ReleasePickingReservations frees the stock that the open outgoing and
// internal moves of the given transfers hold, the reference's _do_unreserve.
// Cancelling a transfer and deleting one both release through it.
func ReleasePickingReservations(ctx context.Context, pool *db.Pool, pickingIDs []int64) error {
	if _, err := pool.Exec(ctx,
		`UPDATE stock_quant q
		 SET reserved_quantity = GREATEST(q.reserved_quantity - r.held, 0), write_date = $2
		 FROM (
		   SELECT m.product_id, m.location_id, SUM(COALESCE(m.quantity, 0)) AS held
		   FROM stock_move m
		   JOIN stock_picking p ON p.id = m.picking_id
		   JOIN stock_picking_type t ON t.id = p.picking_type_id
		   WHERE m.picking_id = ANY($1)
		     AND m.state IN ('assigned', 'partially_available')
		     AND t.code IN ('outgoing', 'internal')
		   GROUP BY m.product_id, m.location_id
		 ) r
		 WHERE q.product_id = r.product_id AND q.location_id = r.location_id`,
		pickingIDs, time.Now().UTC()); err != nil {
		return fmt.Errorf("release reservations of pickings %v: %w", pickingIDs, err)
	}
	return nil
}

// pickingMove is one stock_move of a transfer, as validatePicking reads it. It
// carries the move state so a done or cancelled move is not counted as an open
// move that still needs reserved quantities.
type pickingMove struct {
	id, productID, srcID, destID int64
	quantity, demand             float64
	state                        string
}

// withoutReservedQuantitiesError is the reference's _get_without_quantities_error_message
// check at the top of button_validate: an outgoing or internal transfer whose
// open moves hold no reserved quantity is refused with UserError instead of
// shipping nothing. Odoo only reaches that check once the transfer is confirmed
// -- a draft transfer is auto-filled by action_confirm first -- so a draft is
// left to the existing path and no error is returned for it.
func withoutReservedQuantitiesError(state string, moves []pickingMove) *operations.ClassifiedError {
	if state == "draft" {
		return nil
	}
	var reserved, demanded float64
	for _, m := range moves {
		if m.state == "done" || m.state == "cancel" {
			continue
		}
		reserved += m.quantity
		demanded += m.demand
	}
	if demanded <= 0 || reserved > 0 {
		return nil
	}
	return &operations.ClassifiedError{
		Class:   operations.OdooUserError,
		Message: "You cannot validate a transfer if no quantities are reserved, or if only non-reserved moves are picked.To force the transfer, encode quantities.",
	}
}

// validatePicking is the reference's button_validate for a transfer with no
// backorder: every move is written with the quantity it actually moved (the
// reserved quantity for an outgoing transfer, otherwise the demand), the source
// quant is decreased and the destination quant increased, and the transfer is
// marked done. Odoo does the same through _action_done.
//
// A transfer that can only be partly reserved is not validated: the reference
// returns the stock.backorder.confirmation wizard and leaves the transfer
// ready, so godo leaves it ready too until backorders are modelled.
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
	code, err := pickingTypeCode(ctx, pool, id)
	if err != nil {
		return err
	}

	rows, err := pool.Query(ctx,
		`SELECT id, COALESCE(quantity, 0)::float8, COALESCE(product_uom_qty, 0)::float8,
		        product_id, location_id, location_dest_id, COALESCE(state, '')
		 FROM stock_move WHERE picking_id = $1 ORDER BY id`, id)
	if err != nil {
		return fmt.Errorf("load moves for picking %d: %w", id, err)
	}
	var moves []pickingMove
	for rows.Next() {
		var m pickingMove
		if err := rows.Scan(&m.id, &m.quantity, &m.demand, &m.productID, &m.srcID, &m.destID, &m.state); err != nil {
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
	reserves := code == "outgoing" || code == "internal"
	if reserves {
		if err := withoutReservedQuantitiesError(state, moves); err != nil {
			return err
		}
		for _, m := range moves {
			if m.quantity < m.demand {
				return nil
			}
		}
	}

	now := time.Now().UTC()
	for _, m := range moves {
		qty := m.quantity
		if qty == 0 {
			qty = m.demand
		}
		if reserves {
			if err := releaseQuantReservation(ctx, pool, m.productID, m.srcID, qty); err != nil {
				return err
			}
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
