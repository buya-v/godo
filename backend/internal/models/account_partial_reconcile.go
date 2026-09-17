package models

import (
	"context"
	"database/sql"
	"fmt"
	"math"

	"github.com/buya-v/godo/internal/db"
)

const (
	accountPartialReconcileModel = "account.partial.reconcile"
	accountPartialReconcileTable = "account_partial_reconcile"
)

// reconcileInvoiceWithPayment links the invoice's receivable/payable line to
// the payment's counterpart line with one account.partial.reconcile row, the
// way the reference's register-payment wizard does. It returns the partial's
// id, or 0 when the invoice has no open receivable/payable line or the payment
// move has no counterpart line.
//
// maxAmount is the amount still to apply (the wizard's amount, capped by what
// is left on the invoice); the partial is the smaller of that and the payment
// line's own balance, so a partial payment reconciles only its own amount.
func reconcileInvoiceWithPayment(ctx context.Context, pool *db.Pool, invoiceMoveID, paymentMoveID int64, maxAmount float64) (int64, error) {
	invoiceLineID, invoiceBalance, ok, err := receivableLineForMove(ctx, pool, invoiceMoveID)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}
	paymentLineID, paymentBalance, ok, err := counterpartLineForMove(ctx, pool, paymentMoveID)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}
	amount := roundCurrency(math.Min(math.Min(maxAmount, math.Abs(invoiceBalance)), math.Abs(paymentBalance)))
	if amount <= 0 {
		return 0, nil
	}
	// The line with the larger (positive) balance is the debit side; for a
	// customer invoice that is the invoice's receivable line and the payment's
	// counterpart line is the credit side, and the reverse for a vendor bill.
	debitLineID, creditLineID := invoiceLineID, paymentLineID
	if invoiceBalance < 0 {
		debitLineID, creditLineID = paymentLineID, invoiceLineID
	}
	var companyID sql.NullInt64
	if err := pool.QueryRow(ctx,
		`SELECT company_id FROM `+accountMoveTable+` WHERE id = $1`, invoiceMoveID).Scan(&companyID); err != nil && err != sql.ErrNoRows {
		return 0, fmt.Errorf("failed to read the company of invoice %d: %w", invoiceMoveID, err)
	}
	var partialID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO `+accountPartialReconcileTable+`
		 (debit_move_id, credit_move_id, amount, debit_amount_currency, credit_amount_currency, company_id)
		 VALUES ($1, $2, $3, $3, $3, $4)
		 RETURNING id`,
		debitLineID, creditLineID, amount, nullInt64Value(companyID)).Scan(&partialID); err != nil {
		return 0, fmt.Errorf("failed to create a partial reconcile for invoice %d: %w", invoiceMoveID, err)
	}
	return partialID, nil
}

// receivableLineForMove returns the first receivable/payable line of a move and
// its balance (debit minus credit).
func receivableLineForMove(ctx context.Context, pool *db.Pool, moveID int64) (int64, float64, bool, error) {
	var lineID int64
	var balance float64
	err := pool.QueryRow(ctx,
		`SELECT l.id, (COALESCE(l.debit, 0) - COALESCE(l.credit, 0))::float8
		 FROM `+accountMoveLineTable+` l
		 JOIN account_account a ON a.id = l.account_id
		 WHERE l.move_id = $1 AND a.internal_type IN ('asset_receivable', 'liability_payable')
		 ORDER BY l.id LIMIT 1`, moveID).Scan(&lineID, &balance)
	if err == sql.ErrNoRows {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("failed to read the receivable line of move %d: %w", moveID, err)
	}
	return lineID, balance, true, nil
}

// counterpartLineForMove returns the first line of a payment's move that is not
// on an outstanding account, i.e. the destination receivable/payable line it
// countersigns the invoice on.
func counterpartLineForMove(ctx context.Context, pool *db.Pool, moveID int64) (int64, float64, bool, error) {
	var lineID int64
	var balance float64
	err := pool.QueryRow(ctx,
		`SELECT l.id, (COALESCE(l.debit, 0) - COALESCE(l.credit, 0))::float8
		 FROM `+accountMoveLineTable+` l
		 JOIN account_account a ON a.id = l.account_id
		 WHERE l.move_id = $1 AND a.internal_type IN ('asset_receivable', 'liability_payable')
		 ORDER BY l.id LIMIT 1`, moveID).Scan(&lineID, &balance)
	if err == sql.ErrNoRows {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("failed to read the counterpart line of move %d: %w", moveID, err)
	}
	return lineID, balance, true, nil
}

// deleteReconciliationsForMoves removes every partial that touches a line of
// one of the given moves and returns the ids of the moves on the other side of
// those partials, so the caller can recompute their payment state after a
// payment is cancelled or deleted.
func deleteReconciliationsForMoves(ctx context.Context, pool *db.Pool, moveIDs []int64) ([]int64, error) {
	if len(moveIDs) == 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx,
		`DELETE FROM `+accountPartialReconcileTable+` p
		 USING `+accountMoveLineTable+` dl, `+accountMoveLineTable+` cl
		 WHERE p.debit_move_id = dl.id AND p.credit_move_id = cl.id
		   AND (dl.move_id = ANY($1) OR cl.move_id = ANY($1))
		 RETURNING CASE WHEN dl.move_id = ANY($1) THEN cl.move_id ELSE dl.move_id END`, moveIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to delete partial reconciles: %w", err)
	}
	defer rows.Close()
	seen := map[int64]bool{}
	var affected []int64
	for rows.Next() {
		var moveID int64
		if err := rows.Scan(&moveID); err != nil {
			return nil, fmt.Errorf("failed to scan an affected move id: %w", err)
		}
		if !seen[moveID] {
			seen[moveID] = true
			affected = append(affected, moveID)
		}
	}
	return affected, rows.Err()
}

// recomputeMovePaymentStates recomputes amount_residual and payment_state for
// each move from the partial reconciles that touch its receivable/payable
// lines, the way the reference's _compute_amount_residual and
// _compute_payment_state do for an invoice: the residual is the open balance of
// those lines after the partials, and the state is 'paid' when it is zero,
// 'partial' when some but not all of the total is reconciled, else 'not_paid'.
// Non-invoice moves keep 'not_paid', matching the reference's neutral default.
//
// The reference only emits 'in_payment' where its overridable
// _get_invoice_in_payment_state() hook returns it, which is the enterprise
// account_accountant module; the pinned reference (community account) returns
// 'paid' there, so a fully settled invoice goes straight to 'paid'. godo has no
// bank statement reconciliation either, so 'in_payment' stays unemitted and is
// recorded as an open divergence rather than fabricated.
func recomputeMovePaymentStates(ctx context.Context, pool *db.Pool, moveIDs []int64) error {
	for _, moveID := range moveIDs {
		if moveID == 0 {
			continue
		}
		var residual float64
		if err := pool.QueryRow(ctx,
			`SELECT COALESCE(SUM(
			     (COALESCE(l.debit, 0) - COALESCE(l.credit, 0))
			     - COALESCE(pd.total, 0) + COALESCE(pc.total, 0)
			 ), 0)::float8
			 FROM `+accountMoveLineTable+` l
			 JOIN account_account a ON a.id = l.account_id
			 LEFT JOIN (SELECT debit_move_id AS line_id, SUM(amount) AS total
			            FROM `+accountPartialReconcileTable+` GROUP BY debit_move_id) pd ON pd.line_id = l.id
			 LEFT JOIN (SELECT credit_move_id AS line_id, SUM(amount) AS total
			            FROM `+accountPartialReconcileTable+` GROUP BY credit_move_id) pc ON pc.line_id = l.id
			 WHERE l.move_id = $1 AND a.internal_type IN ('asset_receivable', 'liability_payable')`, moveID).Scan(&residual); err != nil {
			return fmt.Errorf("failed to compute the residual of move %d: %w", moveID, err)
		}
		var moveState, moveType string
		if err := pool.QueryRow(ctx,
			`SELECT COALESCE(state, ''), COALESCE(move_type, '') FROM `+accountMoveTable+` WHERE id = $1`, moveID).
			Scan(&moveState, &moveType); err != nil {
			return fmt.Errorf("failed to read the state of move %d: %w", moveID, err)
		}
		paymentState := "not_paid"
		if moveState == "posted" && isInvoiceMoveType(moveType) {
			linked, err := moveHasPartials(ctx, pool, moveID)
			if err != nil {
				return err
			}
			switch {
			case math.Abs(residual) < 0.005:
				paymentState = "paid"
			case linked:
				paymentState = "partial"
			}
		}
		if _, err := pool.Exec(ctx,
			`UPDATE `+accountMoveTable+` SET payment_state = $1, amount_residual = $2, write_date = CURRENT_TIMESTAMP WHERE id = $3`,
			paymentState, residual, moveID); err != nil {
			return fmt.Errorf("failed to store the payment state of move %d: %w", moveID, err)
		}
	}
	return nil
}

// moveHasPartials reports whether any partial reconcile touches a line of the
// move.
func moveHasPartials(ctx context.Context, pool *db.Pool, moveID int64) (bool, error) {
	var linked bool
	if err := pool.QueryRow(ctx,
		`SELECT EXISTS(
		   SELECT 1 FROM `+accountPartialReconcileTable+` p
		   JOIN `+accountMoveLineTable+` dl ON dl.id = p.debit_move_id
		   JOIN `+accountMoveLineTable+` cl ON cl.id = p.credit_move_id
		   WHERE dl.move_id = $1 OR cl.move_id = $1)`, moveID).Scan(&linked); err != nil {
		return false, fmt.Errorf("failed to check the reconciliations of move %d: %w", moveID, err)
	}
	return linked, nil
}

// recomputePaymentStatesForPayments mirrors the reference's _compute_state for
// the register flow: a posted payment becomes 'paid' once every invoice (or
// bill) it is reconciled with is itself 'paid', and stays 'in_process' while
// any of them is only partially settled. Payments in another state
// (draft/canceled) are left alone. The reference's other 'paid' branch -- the
// payment's liquidity line fully reconciled with a bank statement -- is not
// modelled because godo has no bank statement reconciliation, so a payment
// sitting on the outstanding account remains 'in_process' until its invoice is
// settled.
func recomputePaymentStatesForPayments(ctx context.Context, pool *db.Pool, paymentIDs []int64) error {
	for _, paymentID := range paymentIDs {
		if paymentID == 0 {
			continue
		}
		var moveID sql.NullInt64
		err := pool.QueryRow(ctx,
			`SELECT move_id FROM `+accountPaymentTable+` WHERE id = $1`, paymentID).Scan(&moveID)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return fmt.Errorf("failed to read the journal entry of payment %d: %w", paymentID, err)
		}
		if !moveID.Valid {
			continue
		}
		rows, err := pool.Query(ctx,
			`SELECT DISTINCT m.id, COALESCE(m.payment_state, '')
			 FROM `+accountPartialReconcileTable+` p
			 JOIN `+accountMoveLineTable+` line ON line.id IN (p.debit_move_id, p.credit_move_id)
			 JOIN `+accountMoveTable+` m ON m.id = line.move_id
			 WHERE line.move_id <> $1
			   AND (p.debit_move_id IN (SELECT id FROM `+accountMoveLineTable+` WHERE move_id = $1)
			        OR p.credit_move_id IN (SELECT id FROM `+accountMoveLineTable+` WHERE move_id = $1))`,
			moveID.Int64)
		if err != nil {
			return fmt.Errorf("failed to read the reconciled moves of payment %d: %w", paymentID, err)
		}
		linked := 0
		allPaid := true
		for rows.Next() {
			var linkedMoveID int64
			var linkedState string
			if err := rows.Scan(&linkedMoveID, &linkedState); err != nil {
				rows.Close()
				return fmt.Errorf("failed to scan a reconciled move of payment %d: %w", paymentID, err)
			}
			linked++
			if linkedState != "paid" {
				allPaid = false
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("failed to read the reconciled moves of payment %d: %w", paymentID, err)
		}
		rows.Close()
		state := "in_process"
		if linked > 0 && allPaid {
			state = "paid"
		}
		if _, err := pool.Exec(ctx,
			`UPDATE `+accountPaymentTable+` SET state = $1, write_date = CURRENT_TIMESTAMP
			 WHERE id = $2 AND state IN ('in_process', 'paid')`, state, paymentID); err != nil {
			return fmt.Errorf("failed to store the state of payment %d: %w", paymentID, err)
		}
	}
	return nil
}
