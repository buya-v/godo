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
// goods. Validating a transfer that did not reach its demand does not complete
// it: it returns the stock.backorder.confirmation wizard action and leaves the
// transfer ready, as the reference does, and the wizard's process choice then
// completes the transfer with what was reserved and creates a backorder for the
// remainder. A receipt takes the same wizard: action_confirm defaults its done
// quantity to the demand, so a receipt left alone validates in full while one
// whose quantity was lowered below the demand asks for a backorder too, and its
// backorder move keeps the remainder as its quantity. A done transfer can be
// returned: a stock.return.picking wizard
// over it fills one line per move, and action_create_returns builds and assigns
// a linked return transfer (createReturnPicking) that validates back into stock
// like any other.
//
// godo models the reference's pick_ids many2many on the backorder wizard (its
// junction is stock_picking_backorder_rel) and reads every transfer a wizard
// names; the reference's per-line to_backorder flag and the wizard-line model
// it lives on remain unmodelled. Both wizard choices are modelled: process
// creates the backorder for the remainder, while process_cancel_backorder
// validates the transfer with what it reserved and creates none, leaving the
// original move's demand untouched. The return wizard's UI is not modelled.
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
		var result interface{} = true
		for _, id := range ids {
			res, err := validatePicking(ctx, pool, id)
			if err != nil {
				return nil, err
			}
			if res != nil {
				result = res
			}
		}
		return result, nil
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

	// The stock.return.picking wizard's action_create_returns builds a return
	// transfer out of the wizard's lines and confirms/assigns it, exactly as
	// the reference does in one call. It returns the act_window the reference
	// returns: a form view of the new transfer, with the wizard's context.
	methodRegistry.Register("stock.return.picking", "action_create_returns", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		pool := poolFor(ctx, dbPool)
		var last int64
		for _, id := range ids {
			newID, err := createReturnPicking(ctx, pool, id)
			if err != nil {
				return nil, err
			}
			last = newID
		}
		return returnPickingAction(last, kwargs), nil
	})

	// The "Create Backorder?" choice of the stock.backorder.confirmation wizard:
	// it completes the transfer with the quantities it reserved and creates a
	// backorder transfer for the remainder, the reference's
	// stock.backorder.confirmation.process.
	if reg.Exists("stock.backorder.confirmation") {
		methodRegistry.Register("stock.backorder.confirmation", "process", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			pool := poolFor(ctx, dbPool)
			contextPickings := contextPickingIDs(kwargs)
			var result interface{} = true
			for _, id := range ids {
				res, err := processBackorderConfirmation(ctx, pool, id, contextPickings)
				if err != nil {
					return nil, err
				}
				if res != nil {
					result = res
				}
			}
			return result, nil
		})

		// The "No Backorder" choice of the same wizard: it validates the
		// transfer with the quantities it reserved and creates no backorder for
		// the remainder, the reference's
		// stock.backorder.confirmation.process_cancel_backorder.
		methodRegistry.Register("stock.backorder.confirmation", "process_cancel_backorder", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			pool := poolFor(ctx, dbPool)
			contextPickings := contextPickingIDs(kwargs)
			var result interface{} = true
			for _, id := range ids {
				res, err := processCancelBackorderConfirmation(ctx, pool, id, contextPickings)
				if err != nil {
					return nil, err
				}
				if res != nil {
					result = res
				}
			}
			return result, nil
		})
	}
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
		// A receipt has nothing to reserve, but the reference's action_confirm
		// still defaults a move's done quantity to its demand, which is why a
		// receipt with no quantity written validates in full and only a receipt
		// whose quantity was lowered below the demand asks for a backorder.
		// Other non-reserving types are only left assigned.
		if code == "incoming" {
			if _, err := pool.Exec(ctx,
				`UPDATE stock_move
				 SET quantity = CASE WHEN COALESCE(quantity, 0) = 0 THEN COALESCE(product_uom_qty, 0) ELSE quantity END,
				     state = 'assigned', write_date = $2
				 WHERE picking_id = $1 AND state IN ('confirmed', 'waiting')`, id, now); err != nil {
				return fmt.Errorf("assign moves for picking %d: %w", id, err)
			}
			return nil
		}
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
	// The reference recomputes a sale.order.line's stored qty_delivered when a
	// linked move's state changes. A cancelled open move contributes nothing, so
	// this is normally a no-op, but doing it here keeps the stored value correct
	// for every line the transfer touched (APP-SALE-001).
	if err := recomputePickingSaleLines(ctx, pool, id); err != nil {
		return err
	}
	return nil
}

// recomputePickingSaleLines refreshes sale.order.line.qty_delivered for every
// line that a transfer's moves link to. A transfer whose moves carry no sale
// line (a plain inventory transfer) is a no-op.
func recomputePickingSaleLines(ctx context.Context, pool *db.Pool, pickingID int64) error {
	rows, err := pool.Query(ctx,
		`SELECT DISTINCT sale_line_id FROM stock_move
		 WHERE picking_id = $1 AND sale_line_id IS NOT NULL`, pickingID)
	if err != nil {
		return fmt.Errorf("load sale lines of picking %d: %w", pickingID, err)
	}
	var lineIDs []int64
	for rows.Next() {
		var lineID int64
		if err := rows.Scan(&lineID); err != nil {
			rows.Close()
			return fmt.Errorf("scan sale line of picking %d: %w", pickingID, err)
		}
		lineIDs = append(lineIDs, lineID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate sale lines of picking %d: %w", pickingID, err)
	}
	for _, lineID := range lineIDs {
		if err := RecomputeSaleLineQtyDelivered(ctx, pool, lineID); err != nil {
			return err
		}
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
	id, productID, srcID, destID, saleLineID int64
	quantity, demand                         float64
	state                                    string
	// picked is the reference's stock.move.picked. button_validate sets it on a
	// transfer's moves before the backorder decision and checks it there; see
	// applyPreActionDonePick and validatePicking.
	picked bool
}

// withoutReservedQuantitiesError is the reference's _sanity_check refusal in
// button_validate: a transfer whose open moves all hold zero quantity is refused
// with UserError instead of completing without moving anything. Odoo applies it
// to every picking type, so it catches an outgoing transfer that reserved
// nothing and a receipt whose quantity was deliberately zeroed alike. Odoo only
// reaches that check once the transfer is confirmed -- validatePicking confirms a
// draft transfer and forces each unpicked move to its demand first, which is why
// a draft never trips it.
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

// applyPreActionDonePick is the reference's _pre_action_done_hook. Before the
// backorder decision button_validate walks a transfer's moves: if any of them
// holds a quantity while none of them is picked, every move is written picked.
// The reference sets picking.move_ids.picked = True, so a move that already
// reached its quantity is marked too and never asks for a backorder by itself.
// A transfer with a picked move already keeps its other moves as they are, and
// a transfer with no quantity at all is left unpicked.
func applyPreActionDonePick(ctx context.Context, pool *db.Pool, moves []pickingMove) ([]pickingMove, error) {
	hasQuantity, hasPick := false, false
	for _, m := range moves {
		if m.quantity != 0 {
			hasQuantity = true
		}
		if m.picked {
			hasPick = true
		}
	}
	if !hasQuantity || hasPick {
		return moves, nil
	}
	now := time.Now().UTC()
	for i := range moves {
		if moves[i].picked {
			continue
		}
		if _, err := pool.Exec(ctx,
			`UPDATE stock_move SET picked = TRUE, write_date = $2 WHERE id = $1`,
			moves[i].id, now); err != nil {
			return nil, fmt.Errorf("mark move %d picked: %w", moves[i].id, err)
		}
		moves[i].picked = true
	}
	return moves, nil
}

// validatePicking is the reference's button_validate for a transfer with no
// backorder: every move is written with the quantity it actually moved (the
// reserved quantity for an outgoing transfer, otherwise the demand), the source
// quant is decreased and the destination quant increased, and the transfer is
// marked done. Odoo does the same through _action_done.
//
// A transfer that can only be partly reserved is not validated: the reference
// returns the stock.backorder.confirmation wizard action and leaves the
// transfer ready, so godo returns the same action and leaves it ready. The
// wizard's process choice then goes through processBackorderConfirmation. A
// draft transfer is confirmed first and its unpicked moves forced to their
// demand, so it validates to done even with nothing on hand.
func validatePicking(ctx context.Context, pool *db.Pool, id int64) (interface{}, error) {
	state, companyID, err := pickingRow(ctx, pool, id)
	if err != nil {
		return nil, err
	}
	if state == "done" {
		return true, nil
	}
	if state == "cancel" {
		return nil, &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: "You cannot validate a cancelled transfer.",
		}
	}
	code, err := pickingTypeCode(ctx, pool, id)
	if err != nil {
		return nil, err
	}
	moves, err := loadPickingMoves(ctx, pool, id)
	if err != nil {
		return nil, err
	}
	if len(moves) == 0 {
		return nil, &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: "There is nothing to validate: the transfer has no moves.",
		}
	}
	if state == "draft" {
		// The reference's button_validate confirms a draft transfer first and
		// treats every move that still reserved nothing as fully picked
		// (move.quantity = demand). A draft delivery therefore completes even
		// with nothing on hand, its source quant going negative, instead of
		// hitting the no-reserved-quantities check that a confirmed transfer
		// gets.
		if err := confirmPicking(ctx, pool, id); err != nil {
			return nil, err
		}
		// Reload the moves: action_confirm has just reserved what it could, and
		// the reference decides whether to force a draft move to its demand by
		// the quantity it holds after that reservation (move.quantity), not
		// before. Reading the pre-confirm rows would overwrite a partial
		// reservation with the full demand and complete a transfer the
		// reference sends to the backorder wizard.
		if moves, err = loadPickingMoves(ctx, pool, id); err != nil {
			return nil, err
		}
		if moves, err = forceDraftPickedQuantities(ctx, pool, id, moves); err != nil {
			return nil, err
		}
		if state, _, err = pickingRow(ctx, pool, id); err != nil {
			return nil, err
		}
	}
	// The reference's _sanity_check runs before the backorder decision for every
	// transfer type, receipts included: once a confirmed transfer's open moves all
	// hold zero quantity it raises the no-quantities UserError. A receipt
	// defaults its quantity to the demand at confirm, so only a client that
	// deliberately zeroes it trips the guard, and a partly received transfer
	// (quantity above zero but below the demand) still goes on to the wizard.
	if err := withoutReservedQuantitiesError(state, moves); err != nil {
		return nil, err
	}
	// The reference's _pre_action_done_hook runs after the sanity check and
	// before the backorder decision: it marks the transfer's moves picked when
	// the transfer holds a quantity but none of its moves is picked yet. This is
	// the write the measurement captures -- a receipt of 5 lowered to a quantity
	// of 3 leaves the wizard answer unchanged but flips picked false -> true.
	if moves, err = applyPreActionDonePick(ctx, pool, moves); err != nil {
		return nil, err
	}
	reserves := code == "outgoing" || code == "internal"
	// The reference's _check_backorder asks for a backorder when any open move
	// either carries a demand while not being picked, or has a picked quantity
	// below its demand. A move that reached its demand but was never picked is
	// therefore still carried to the wizard, which is why picked drives the
	// decision rather than quantity alone. godo has no stock.move.line, so a
	// picked move's picked quantity is its quantity. The auto-pick above marks
	// every move of an ordinary transfer, so this reduces to the quantity
	// comparison the previous slices used; it only differs when a client leaves
	// a move unpicked (a mixed transfer) and that move still carries a demand.
	for _, m := range moves {
		if m.state == "done" || m.state == "cancel" {
			continue
		}
		if (m.demand != 0 && !m.picked) || m.quantity < m.demand {
			return backorderWizardAction(id), nil
		}
	}
	if err := completePicking(ctx, pool, id, companyID, moves, reserves, true); err != nil {
		return nil, err
	}
	return true, nil
}

// loadPickingMoves reads a transfer's moves in id order.
func loadPickingMoves(ctx context.Context, pool *db.Pool, id int64) ([]pickingMove, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, COALESCE(quantity, 0)::float8, COALESCE(product_uom_qty, 0)::float8,
		        product_id, location_id, location_dest_id, COALESCE(state, ''),
		        COALESCE(sale_line_id, 0), COALESCE(picked, FALSE)
		 FROM stock_move WHERE picking_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, fmt.Errorf("load moves for picking %d: %w", id, err)
	}
	defer rows.Close()
	var moves []pickingMove
	for rows.Next() {
		var m pickingMove
		if err := rows.Scan(&m.id, &m.quantity, &m.demand, &m.productID, &m.srcID, &m.destID, &m.state, &m.saleLineID, &m.picked); err != nil {
			return nil, fmt.Errorf("scan move for picking %d: %w", id, err)
		}
		moves = append(moves, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read moves for picking %d: %w", id, err)
	}
	return moves, nil
}

// shouldForceDraftQuantity mirrors the reference's button_validate treatment of
// a draft transfer after it confirms it: a move that reserved nothing but still
// carries a demand is written as fully picked, so the transfer ships the demand
// even when no stock was available.
func shouldForceDraftQuantity(quantity, demand float64) bool {
	return quantity == 0 && demand != 0
}

// forceDraftPickedQuantities applies shouldForceDraftQuantity to a draft
// transfer's moves and returns them with the forced quantities so the caller
// does not have to reload them.
func forceDraftPickedQuantities(ctx context.Context, pool *db.Pool, id int64, moves []pickingMove) ([]pickingMove, error) {
	now := time.Now().UTC()
	for i := range moves {
		if !shouldForceDraftQuantity(moves[i].quantity, moves[i].demand) {
			continue
		}
		if _, err := pool.Exec(ctx,
			`UPDATE stock_move SET quantity = $2, write_date = $3 WHERE id = $1`,
			moves[i].id, moves[i].demand, now); err != nil {
			return nil, fmt.Errorf("force draft quantity of move %d: %w", moves[i].id, err)
		}
		moves[i].quantity = moves[i].demand
	}
	return moves, nil
}

// completePicking writes every open move done with the quantity it actually
// moved, releases what it reserved, and moves the goods between the quants.
// setDemandToDone reproduces the move split the reference performs when a
// backorder is created (the original move keeps only the done quantity as its
// demand); without it the demand is left untouched, as when the wizard's
// no-backorder choice validates the transfer.
func completePicking(ctx context.Context, pool *db.Pool, id int64, companyID interface{}, moves []pickingMove, reserves, setDemandToDone bool) error {
	now := time.Now().UTC()
	for _, m := range moves {
		if m.state == "done" || m.state == "cancel" {
			continue
		}
		qty := m.quantity
		if !reserves && qty == 0 {
			qty = m.demand
		}
		if reserves {
			if err := releaseQuantReservation(ctx, pool, m.productID, m.srcID, qty); err != nil {
				return err
			}
		}
		if setDemandToDone {
			if _, err := pool.Exec(ctx,
				`UPDATE stock_move SET state = 'done', quantity = $2, product_uom_qty = $2, date = $3, write_date = $3 WHERE id = $1`,
				m.id, qty, now); err != nil {
				return fmt.Errorf("done move %d: %w", m.id, err)
			}
		} else if _, err := pool.Exec(ctx,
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
	// Sale_stock's stored qty_delivered is maintained when a linked move is
	// written. Validating a delivery, completing a backorder and validating a
	// return all funnel through completePicking, so refresh the lines now
	// (APP-SALE-001).
	if err := recomputePickingSaleLines(ctx, pool, id); err != nil {
		return err
	}
	// Sale_stock's stored sale.order.effective_date is maintained when one of
	// the order's transfers reaches done. completePicking is the single path a
	// transfer takes to done, so refresh the linked order here (APP-ACC-001l).
	if err := recomputeSaleOrderEffectiveDate(ctx, pool, id); err != nil {
		return err
	}
	return nil
}

// recomputeSaleOrderEffectiveDate refreshes sale.order.effective_date, the
// sale_stock stored compute "Completion date of the first delivery order"
// (depends on picking_ids.date_done). The reference derives it from
// self.picking_ids filtered to the transfers whose state is 'done' and whose
// location_dest_id.usage is 'customer', storing min(date_done) or False when
// there is none. godo has no stored computes, so completePicking calls this
// when a transfer reaches done. It re-derives the value from ALL of the
// order's done customer transfers rather than stamping the transfer that just
// completed: a backorder completed out of order must still leave the earliest
// date in place. A transfer with no sale_id (a plain inventory transfer) is a
// no-op.
func recomputeSaleOrderEffectiveDate(ctx context.Context, pool *db.Pool, pickingID int64) error {
	var orderID *int64
	if err := pool.QueryRow(ctx,
		`SELECT sale_id FROM stock_picking WHERE id = $1`, pickingID).Scan(&orderID); err != nil {
		return fmt.Errorf("read sale order of picking %d: %w", pickingID, err)
	}
	if orderID == nil || *orderID == 0 {
		return nil
	}
	if _, err := pool.Exec(ctx,
		`UPDATE sale_order o
		 SET effective_date = (
		       SELECT MIN(p.date_done)
		       FROM stock_picking p
		       JOIN stock_location l ON l.id = p.location_dest_id
		       WHERE p.sale_id = o.id
		         AND p.state = 'done'
		         AND l.usage = 'customer'
		     ), write_date = $2
		 WHERE o.id = $1`, *orderID, time.Now().UTC()); err != nil {
		return fmt.Errorf("recompute effective_date of sale order %d: %w", *orderID, err)
	}
	// sale_stock's account_move._compute_delivery_date depends on
	// line_ids.sale_line_ids.order_id.effective_date, so when the order's
	// completion date changes an invoice already linked to the order picks the
	// new date up (APP-ACC-001m). An invoice that is not linked to the order --
	// e.g. one created before any delivery but not written after -- is left
	// alone. The reference recomputes over ALL the invoice's linked orders and
	// assigns max() only when a truthy date exists, so a manual delivery_date is
	// never cleared by this path. Only DRAFT moves move: measured on the pinned
	// reference (APP-ACC-001n), a posted invoice's stored delivery_date does not
	// follow a later effective_date, because account.move.write declines the
	// recompute on a posted move even though the sale_stock compute itself
	// carries no state condition.
	if _, err := pool.Exec(ctx,
		`WITH affected AS (
		     SELECT DISTINCT aml.move_id
		     FROM `+accountMoveLineTable+` aml
		     JOIN `+saleOrderLineInvoiceRelTable+` rel ON rel.invoice_line_id = aml.id
		     JOIN sale_order_line sol ON sol.id = rel.order_line_id
		     WHERE sol.order_id = $1
		 ),
		 per_invoice AS (
		     SELECT aml.move_id, MAX(so.effective_date) AS max_effective
		     FROM `+accountMoveLineTable+` aml
		     JOIN `+saleOrderLineInvoiceRelTable+` rel ON rel.invoice_line_id = aml.id
		     JOIN sale_order_line sol ON sol.id = rel.order_line_id
		     JOIN `+saleOrderTable+` so ON so.id = sol.order_id
		     WHERE aml.move_id IN (SELECT move_id FROM affected)
		     GROUP BY aml.move_id
		 )
		 UPDATE `+accountMoveTable+` am
		 SET delivery_date = pi.max_effective::date, write_date = $2
		 FROM per_invoice pi
		 WHERE am.id = pi.move_id
		   AND am.state = 'draft'
		   AND pi.max_effective IS NOT NULL`,
		*orderID, time.Now().UTC()); err != nil {
		return fmt.Errorf("recompute delivery_date of the invoices of sale order %d: %w", *orderID, err)
	}
	return nil
}

// backorderWizardAction mirrors the reference's _action_generate_backorder_wizard:
// an act_window for the stock.backorder.confirmation wizard carrying the
// pickings to validate in its context. It is what button_validate returns
// instead of completing a transfer that is only partly reserved.
func backorderWizardAction(id int64) map[string]interface{} {
	return map[string]interface{}{
		"name":      "Create Backorder?",
		"type":      "ir.actions.act_window",
		"view_mode": "form",
		"res_model": "stock.backorder.confirmation",
		"target":    "new",
		"context": map[string]interface{}{
			"button_validate_picking_ids": []interface{}{id},
			"default_pick_ids":            []interface{}{[]interface{}{4, id}},
			"default_show_transfers":      false,
		},
	}
}

// returnPickingAction is the act_window stock.return.picking.action_create_returns
// returns for the transfer it built: the reference's literal dict, whose res_id
// is the new transfer and whose context is the wizard environment's context,
// i.e. the context the call carried. godo echoes the call context, returning an
// empty mapping when the call had none, so the action always carries the key.
func returnPickingAction(returnID int64, kwargs map[string]interface{}) map[string]interface{} {
	callContext, ok := kwargs["context"].(map[string]interface{})
	if !ok {
		callContext = map[string]interface{}{}
	}
	return map[string]interface{}{
		"name":      "Returned Picking",
		"view_mode": "form",
		"res_model": "stock.picking",
		"res_id":    returnID,
		"type":      "ir.actions.act_window",
		"context":   callContext,
	}
}

// backorderWizardPickingIDs loads the transfers a backorder confirmation
// wizard was opened for. The reference carries them in its pick_ids many2many
// (junction stock_picking_backorder_rel) and one wizard may name several, so
// godo reads all of them rather than a single picking_id. The reference's
// process reaches the transfers through the wizard's
// backorder_confirmation_line_ids or the button_validate_picking_ids the action
// context carries; godo models no wizard lines, so it reads pick_ids directly.
// A wizard that exists but names no transfer yields an empty list and the
// caller falls back to the call context; a missing wizard is a UserError.
func backorderWizardPickingIDs(ctx context.Context, pool *db.Pool, wizardID int64) ([]int64, error) {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stock_backorder_confirmation WHERE id = $1)`, wizardID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("load backorder wizard %d: %w", wizardID, err)
	}
	if !exists {
		return nil, &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: fmt.Sprintf("Backorder confirmation wizard %d does not exist.", wizardID),
		}
	}
	rows, err := pool.Query(ctx, `SELECT stock_picking_id FROM stock_picking_backorder_rel WHERE stock_backorder_confirmation_id = $1 ORDER BY stock_picking_id`, wizardID)
	if err != nil {
		return nil, fmt.Errorf("load backorder wizard %d pick_ids: %w", wizardID, err)
	}
	defer rows.Close()
	pickingIDs := []int64{}
	for rows.Next() {
		var pickingID int64
		if err := rows.Scan(&pickingID); err != nil {
			return nil, fmt.Errorf("scan backorder wizard %d pick_ids: %w", wizardID, err)
		}
		pickingIDs = append(pickingIDs, pickingID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load backorder wizard %d pick_ids: %w", wizardID, err)
	}
	return pickingIDs, nil
}

// processBackorderConfirmation is the wizard's "Create Backorder?" choice: it
// completes the transfer with the quantities it reserved and creates a
// backorder transfer for the part of the demand that was not reserved, the
// reference's stock.backorder.confirmation.process. The reference validates
// again with skip_backorder set; godo performs the same split directly.
func processBackorderConfirmation(ctx context.Context, pool *db.Pool, wizardID int64, contextPickings []int64) (interface{}, error) {
	pickingIDs, err := backorderWizardPickingIDs(ctx, pool, wizardID)
	if err != nil {
		return nil, err
	}
	if len(pickingIDs) == 0 {
		// A client that follows the action button_validate returned creates the
		// wizard from its context (default_pick_ids); a wizard created without
		// pick_ids falls back to the transfers that action carried as
		// button_validate_picking_ids, which the reference's process also honours.
		pickingIDs = contextPickings
	}
	for _, id := range pickingIDs {
		if err := processBackorderPicking(ctx, pool, id); err != nil {
			return nil, err
		}
	}
	return true, nil
}

// processBackorderPicking completes one transfer with what it reserved and
// creates its backorder.
func processBackorderPicking(ctx context.Context, pool *db.Pool, pickingID int64) error {
	state, companyID, err := pickingRow(ctx, pool, pickingID)
	if err != nil {
		return err
	}
	if state == "done" || state == "cancel" {
		return nil
	}
	code, err := pickingTypeCode(ctx, pool, pickingID)
	if err != nil {
		return err
	}
	moves, err := loadPickingMoves(ctx, pool, pickingID)
	if err != nil {
		return err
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
	}
	if _, err := createBackorderPicking(ctx, pool, pickingID, companyID, moves, reserves); err != nil {
		return err
	}
	if err := completePicking(ctx, pool, pickingID, companyID, moves, reserves, true); err != nil {
		return err
	}
	return nil
}

// processCancelBackorderConfirmation is the wizard's "No Backorder" choice: it
// validates the transfer with the quantities it reserved and creates no
// backorder transfer, the reference's
// stock.backorder.confirmation.process_cancel_backorder. The reference
// re-validates with skip_backorder set and passes the wizard's pick_ids as
// picking_ids_not_to_backorder, so its _create_backorder split never runs:
// unlike process, the original move keeps its full demand even though only the
// reserved quantity moved.
func processCancelBackorderConfirmation(ctx context.Context, pool *db.Pool, wizardID int64, contextPickings []int64) (interface{}, error) {
	pickingIDs, err := backorderWizardPickingIDs(ctx, pool, wizardID)
	if err != nil {
		return nil, err
	}
	if len(pickingIDs) == 0 {
		// As with process, a wizard created without pick_ids falls back to the
		// transfers button_validate carried as button_validate_picking_ids.
		pickingIDs = contextPickings
	}
	for _, id := range pickingIDs {
		if err := cancelBackorderPicking(ctx, pool, id); err != nil {
			return nil, err
		}
	}
	return true, nil
}

// cancelBackorderPicking completes one transfer with what it reserved without
// creating a backorder. It is processBackorderPicking without the split: the
// reference validates with skip_backorder, so _create_backorder is skipped and
// completePicking is asked to leave each move's demand alone.
func cancelBackorderPicking(ctx context.Context, pool *db.Pool, pickingID int64) error {
	state, companyID, err := pickingRow(ctx, pool, pickingID)
	if err != nil {
		return err
	}
	if state == "done" || state == "cancel" {
		return nil
	}
	code, err := pickingTypeCode(ctx, pool, pickingID)
	if err != nil {
		return err
	}
	moves, err := loadPickingMoves(ctx, pool, pickingID)
	if err != nil {
		return err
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
	}
	return completePicking(ctx, pool, pickingID, companyID, moves, reserves, false)
}

// contextPickingIDs reads button_validate_picking_ids from a call's context,
// the transfers the reference's backorder wizard processes.
func contextPickingIDs(kwargs map[string]interface{}) []int64 {
	callContext, _ := kwargs["context"].(map[string]interface{})
	raw, _ := callContext["button_validate_picking_ids"].([]interface{})
	ids := make([]int64, 0, len(raw))
	for _, value := range raw {
		if id := refIDOrZero(value); id != 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// createBackorderPicking copies a transfer into a new confirmed transfer
// (backorder_id links it back) and gives each move whose demand was not
// reached a copy carrying the remainder, the reference's _create_backorder.
// It returns the new transfer's id, or 0 when nothing was left over.
//
// reserves distinguishes a reserving transfer from a receipt. An outgoing or
// internal backorder is left confirmed with nothing reserved on its move; a
// receipt backorder is assigned and its move already carries the remainder as
// its done quantity, because the reference's incoming confirm defaults quantity
// to the demand.
func createBackorderPicking(ctx context.Context, pool *db.Pool, pickingID int64, companyID interface{}, moves []pickingMove, reserves bool) (int64, error) {
	type remainder struct {
		productID, srcID, destID, saleLineID int64
		quantity                             float64
	}
	var rest []remainder
	for _, m := range moves {
		if m.state == "done" || m.state == "cancel" {
			continue
		}
		if remaining := m.demand - m.quantity; remaining > 0 {
			rest = append(rest, remainder{m.productID, m.srcID, m.destID, m.saleLineID, remaining})
		}
	}
	if len(rest) == 0 {
		return 0, nil
	}

	var (
		name                      string
		typeID, srcID, destID     int64
		origin, partnerID, userID interface{}
		scheduled                 interface{}
	)
	if err := pool.QueryRow(ctx,
		`SELECT name, picking_type_id, location_id, location_dest_id, origin, partner_id, user_id, scheduled_date
		 FROM stock_picking WHERE id = $1`, pickingID).
		Scan(&name, &typeID, &srcID, &destID, &origin, &partnerID, &userID, &scheduled); err != nil {
		return 0, fmt.Errorf("load picking %d for a backorder: %w", pickingID, err)
	}

	now := time.Now().UTC()
	// The reference names the backorder from its operation type's sequence
	// (the copy recomputes the name); godo does the same and keeps the
	// original name with a suffix only when the type has no sequence.
	backorderName, hasSequenceName, err := nextPickingName(ctx, pool, typeID)
	if err != nil {
		return 0, fmt.Errorf("name backorder of picking %d: %w", pickingID, err)
	}
	if !hasSequenceName {
		backorderName = name + "-BACK"
	}
	var backorderID int64
	backorderState := "confirmed"
	moveState := "confirmed"
	var moveQuantity float64
	if !reserves {
		backorderState = "assigned"
		moveState = "assigned"
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO stock_picking
		   (name, origin, state, picking_type_id, partner_id, location_id, location_dest_id,
		    backorder_id, user_id, company_id, scheduled_date, create_date, write_date)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
		 RETURNING id`,
		backorderName, origin, backorderState, typeID, partnerID, srcID, destID, pickingID, userID, companyID, scheduled, now).
		Scan(&backorderID); err != nil {
		return 0, fmt.Errorf("create backorder of picking %d: %w", pickingID, err)
	}

	for _, r := range rest {
		moveQuantity = 0
		if !reserves {
			moveQuantity = r.quantity
		}
		// The reference copies the unfulfilled move, so the backorder move keeps
		// the sale.order.line link the original carried (_create_backorder). That
		// link is what sale.order.line.qty_delivered sums once the backorder is
		// delivered too.
		if _, err := pool.Exec(ctx,
			`INSERT INTO stock_move
			   (name, product_id, product_uom_qty, quantity, location_id, location_dest_id,
			    picking_id, state, date, sale_line_id, company_id, create_date, write_date)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $9, $9)`,
			name, r.productID, r.quantity, moveQuantity, r.srcID, r.destID, backorderID, moveState, now, nullableRefID(r.saleLineID), companyID); err != nil {
			return 0, fmt.Errorf("create backorder move for picking %d: %w", backorderID, err)
		}
	}
	return backorderID, nil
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

// createReturnPicking reproduces stock.return.picking.action_create_returns:
// for the wizard's non-zero lines it builds a new draft return transfer whose
// source is the original picking's destination and whose destination is the
// return type's default destination (the original source for a receipt's
// return), then confirms and assigns it. The new transfer links back to the
// original through return_id and each move through origin_returned_move_id,
// as the reference's _prepare_picking_vals does. It returns the new transfer's
// id, the value the reference's action returns.
func createReturnPicking(ctx context.Context, pool *db.Pool, wizardID int64) (int64, error) {
	var pickingID int64
	err := pool.QueryRow(ctx, `SELECT picking_id FROM stock_return_picking WHERE id = $1`, wizardID).Scan(&pickingID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: fmt.Sprintf("Return picking wizard %d does not exist.", wizardID),
		}
	}
	if err != nil {
		return 0, fmt.Errorf("load return wizard %d: %w", wizardID, err)
	}

	var (
		origName         string
		origTypeID       int64
		origSrc, origDst int64
		partnerID        interface{}
		companyID        interface{}
	)
	if err := pool.QueryRow(ctx,
		`SELECT name, picking_type_id, location_id, location_dest_id, partner_id, company_id
		 FROM stock_picking WHERE id = $1`, pickingID).
		Scan(&origName, &origTypeID, &origSrc, &origDst, &partnerID, &companyID); err != nil {
		return 0, fmt.Errorf("load original picking %d: %w", pickingID, err)
	}

	var (
		returnTypeID   int64
		returnTypeCode string
		returnTypeDest interface{}
	)
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(t.return_picking_type_id, t.id),
		        COALESCE(rt.code, t.code),
		        rt.default_location_dest_id
		 FROM stock_picking_type t
		 LEFT JOIN stock_picking_type rt ON rt.id = t.return_picking_type_id
		 WHERE t.id = $1`, origTypeID).
		Scan(&returnTypeID, &returnTypeCode, &returnTypeDest); err != nil {
		return 0, fmt.Errorf("load return type of picking %d: %w", pickingID, err)
	}

	src, dst := returnPickingLocations(returnTypeCode, refIDOrZero(returnTypeDest), origSrc, origDst)

	// The wizard line points at the original move; the return move copies that
	// move's sale_line_id, as the reference's return does, so a returned
	// delivery stays linked to the order line whose qty_delivered it reduces.
	// It also copies the line's to_refund, which stock_account's
	// _prepare_move_default_values stamps on the move only when set, so a
	// return that only corrects stock does not lower the delivered quantity.
	rows, err := pool.Query(ctx,
		`SELECT COALESCE(l.move_id, 0), l.product_id, COALESCE(l.quantity, 0)::float8,
		        COALESCE(m.sale_line_id, 0), COALESCE(l.to_refund, TRUE)
		 FROM stock_return_picking_line l
		 LEFT JOIN stock_move m ON m.id = l.move_id
		 WHERE l.wizard_id = $1 ORDER BY l.id`, wizardID)
	if err != nil {
		return 0, fmt.Errorf("load return lines of wizard %d: %w", wizardID, err)
	}
	type returnLine struct {
		moveID, productID, saleLineID int64
		quantity                      float64
		toRefund                      bool
	}
	var lines []returnLine
	var anyQuantity bool
	for rows.Next() {
		var line returnLine
		if err := rows.Scan(&line.moveID, &line.productID, &line.quantity, &line.saleLineID, &line.toRefund); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan return line of wizard %d: %w", wizardID, err)
		}
		lines = append(lines, line)
		if line.quantity != 0 {
			anyQuantity = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("read return lines of wizard %d: %w", wizardID, err)
	}
	if len(lines) == 0 || !anyQuantity {
		return 0, &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: "Please specify at least one non-zero quantity.",
		}
	}

	// The reference builds the return by copying the original transfer
	// (stock_picking_return._create_return: picking_id.copy), so the return
	// keeps the original partner whatever its type. Its name is recomputed from
	// the return operation type's sequence, so a goods return is numbered from
	// the incoming type and godo falls back to <delivery>-RET only when that
	// type has no sequence.
	returnPartner := partnerID

	returnName, hasSequenceName, err := nextPickingName(ctx, pool, returnTypeID)
	if err != nil {
		return 0, fmt.Errorf("name return of picking %d: %w", pickingID, err)
	}
	if !hasSequenceName {
		returnName = origName + "-RET"
	}

	now := time.Now().UTC()
	var returnID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO stock_picking
		   (name, origin, state, picking_type_id, partner_id, location_id, location_dest_id,
		    return_id, company_id, scheduled_date, create_date, write_date)
		 VALUES ($1, $2, 'draft', $3, $4, $5, $6, $7, $8, $9, $9, $9)
		 RETURNING id`,
		returnName, "Return of "+origName, returnTypeID, returnPartner, src, dst, pickingID, companyID, now).
		Scan(&returnID); err != nil {
		return 0, fmt.Errorf("create return picking for %d: %w", pickingID, err)
	}

	for _, line := range lines {
		if line.quantity == 0 {
			continue
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO stock_move
			   (name, product_id, product_uom_qty, quantity, location_id, location_dest_id,
			    picking_id, state, date, origin_returned_move_id, sale_line_id, company_id, to_refund, create_date, write_date)
			 VALUES ($1, $2, $3, 0, $4, $5, $6, 'draft', $7, $8, $9, $10, $11, $7, $7)`,
			origName, line.productID, line.quantity, src, dst, returnID, now, nullableRefID(line.moveID), nullableRefID(line.saleLineID), companyID, line.toRefund); err != nil {
			return 0, fmt.Errorf("create return move for picking %d: %w", returnID, err)
		}
	}

	// The reference confirms and assigns the new transfer in the same action,
	// so a return to stock is reserved and a receipt's return is ready.
	if err := confirmPicking(ctx, pool, returnID); err != nil {
		return 0, err
	}
	if err := assignPicking(ctx, pool, returnID); err != nil {
		return 0, err
	}
	return returnID, nil
}

// returnPickingLocations mirrors the reference: the return leaves from the
// original transfer's destination and its destination is the return type's
// default destination only for an incoming (stock-returning) type; a
// receipt's return goes back to the original source. An incoming type with no
// default destination falls back to the original source so the transfer stays
// valid; the reference's seeded incoming type always has one.
func returnPickingLocations(returnTypeCode string, returnTypeDest, origSrc, origDst int64) (int64, int64) {
	if returnTypeCode == "incoming" && returnTypeDest != 0 {
		return origDst, returnTypeDest
	}
	return origDst, origSrc
}

// nullableRefID renders a zero id as NULL for a nullable many2one column.
func nullableRefID(id int64) interface{} {
	if id == 0 {
		return nil
	}
	return id
}

// refIDOrZero reads a nullable integer column scanned into interface{} as an
// id, yielding 0 for NULL and for any unexpected type.
func refIDOrZero(value interface{}) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}
