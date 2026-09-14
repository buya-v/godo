package models

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/sequence"
)

const (
	accountPaymentModel = "account.payment"
	accountPaymentTable = "account_payment"
	// paymentSequenceCode is the ir_sequence code the migration seeds for the
	// bank payment journal entry number; the reference's name is
	// P<journal code>/<year>/<number> (e.g. PBNK1/2026/00001).
	paymentSequenceCode = "account.payment.bank"
	// paymentLineLabel is the label the reference writes on both lines of a
	// payment's journal entry (its memo defaults to the payment method name).
	paymentLineLabel = "Manual Payment"
)

// registerAccountPaymentMethods registers account.payment.action_post,
// action_cancel and action_draft. action_post is the slice of the reference's
// payment lifecycle this task covers: it validates the payment is a draft,
// creates the balanced account.move with the outstanding line and the
// destination counterpart line, posts that move and links it back on the
// payment (state in_process). The reference additionally creates a
// partial-reconcile against the partner's open items and can settle to
// 'paid'; that reconciliation is slice 2 and is not modelled here.
func registerAccountPaymentMethods(dbPool *db.Pool, reg *registry.Registry) {
	if reg == nil || !reg.Exists(accountPaymentModel) {
		return
	}
	methodRegistry := registry.GetMethodRegistry()

	methodRegistry.Register(accountPaymentModel, "action_post", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return nil, nil
		}
		pool := poolFor(ctx, dbPool)
		payments, err := loadAccountPaymentsForPost(ctx, pool, ids)
		if err != nil {
			return nil, err
		}
		if len(payments) != len(ids) {
			return nil, &operations.ClassifiedError{
				Class:   operations.OdooUserError,
				Message: "Record does not exist or has been deleted.",
			}
		}
		for _, payment := range payments {
			if payment.journalID == 0 {
				return nil, &operations.ClassifiedError{
					Class:   operations.OdooUserError,
					Message: "Please set a journal on the payment.",
				}
			}
			if payment.state != "draft" {
				return nil, &operations.ClassifiedError{
					Class:   operations.OdooUserError,
					Message: "You can only post payments that are in draft state.",
				}
			}
		}
		for _, payment := range payments {
			if err := postAccountPayment(ctx, pool, reg, payment); err != nil {
				return nil, err
			}
		}
		// The reference's action_post ends with a write and returns None.
		return nil, nil
	})

	methodRegistry.Register(accountPaymentModel, "action_cancel", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return nil, nil
		}
		pool := poolFor(ctx, dbPool)
		payments, err := loadAccountPaymentsForPost(ctx, pool, ids)
		if err != nil {
			return nil, err
		}
		if len(payments) != len(ids) {
			return nil, &operations.ClassifiedError{
				Class:   operations.OdooUserError,
				Message: "Record does not exist or has been deleted.",
			}
		}
		var moveIDs []int64
		for _, payment := range payments {
			if payment.moveID.Valid {
				moveIDs = append(moveIDs, payment.moveID.Int64)
			}
		}
		// Cancelling a payment undoes its reconciliation, as the reference's
		// action_cancel does when it removes the counterpart move: the partials
		// touching the payment's move are deleted and the invoices on the other
		// side have their residual and payment state recomputed.
		affected, err := deleteReconciliationsForMoves(ctx, pool, moveIDs)
		if err != nil {
			return nil, err
		}
		// The reference cancels the payment's journal entry, then writes state
		// 'canceled'. godo's cancelAccountMoves writes state 'cancel' without
		// requiring the move to be a draft first.
		if err := cancelAccountMoves(ctx, pool, reg, moveIDs); err != nil {
			return nil, err
		}
		if err := writeAccountPaymentState(ctx, pool, ids, "canceled"); err != nil {
			return nil, err
		}
		if err := recomputeMovePaymentStates(ctx, pool, affected); err != nil {
			return nil, err
		}
		return nil, nil
	})

	methodRegistry.Register(accountPaymentModel, "action_draft", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return nil, nil
		}
		pool := poolFor(ctx, dbPool)
		payments, err := loadAccountPaymentsForPost(ctx, pool, ids)
		if err != nil {
			return nil, err
		}
		if len(payments) != len(ids) {
			return nil, &operations.ClassifiedError{
				Class:   operations.OdooUserError,
				Message: "Record does not exist or has been deleted.",
			}
		}
		var moveIDs []int64
		for _, payment := range payments {
			if payment.moveID.Valid {
				moveIDs = append(moveIDs, payment.moveID.Int64)
			}
		}
		// The reference's action_draft resets the payment's move to draft with
		// button_draft, then writes state 'draft'. It keeps the move link: the
		// move is renamed "Draft Entry <name>" and move_id still points at it.
		if len(moveIDs) > 0 {
			if _, err := pool.Exec(ctx,
				`UPDATE `+accountMoveTable+` SET state = 'draft', write_date = CURRENT_TIMESTAMP WHERE id = ANY($1)`,
				moveIDs); err != nil {
				return nil, fmt.Errorf("failed to reset payment journal entries to draft: %w", err)
			}
		}
		if _, err := pool.Exec(ctx,
			`UPDATE `+accountPaymentTable+` SET state = 'draft', write_date = CURRENT_TIMESTAMP WHERE id = ANY($1)`,
			ids); err != nil {
			return nil, fmt.Errorf("failed to reset payments to draft: %w", err)
		}
		return nil, nil
	})

	registerAccountPaymentUnlinkPostDelete()
}

// accountPaymentForPost is the subset of account.payment action_post and its
// lifecycle methods need.
type accountPaymentForPost struct {
	id                   int64
	state                string
	moveID               sql.NullInt64
	journalID            int64
	journalCode          string
	companyID            sql.NullInt64
	partnerID            sql.NullInt64
	amount               float64
	paymentType          string
	outstandingAccountID sql.NullInt64
	destinationAccountID sql.NullInt64
	date                 string
}

// loadAccountPaymentsForPost reads the payment fields the lifecycle methods
// use. A missing id contributes no row, so the caller can compare the length
// with the request.
func loadAccountPaymentsForPost(ctx context.Context, pool *db.Pool, ids []int64) ([]accountPaymentForPost, error) {
	rows, err := pool.Query(ctx,
		`SELECT p.id, COALESCE(p.state, ''), p.move_id, p.journal_id, COALESCE(j.code, ''),
		        p.company_id, p.partner_id, COALESCE(p.amount, 0)::float8, COALESCE(p.payment_type, ''),
		        p.outstanding_account_id, p.destination_account_id, COALESCE(p.date::text, '')
		 FROM `+accountPaymentTable+` p
		 LEFT JOIN account_journal j ON j.id = p.journal_id
		 WHERE p.id = ANY($1)
		 ORDER BY p.id`, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to read payments for posting: %w", err)
	}
	defer rows.Close()
	var payments []accountPaymentForPost
	for rows.Next() {
		var payment accountPaymentForPost
		if err := rows.Scan(&payment.id, &payment.state, &payment.moveID, &payment.journalID,
			&payment.journalCode, &payment.companyID, &payment.partnerID, &payment.amount,
			&payment.paymentType, &payment.outstandingAccountID, &payment.destinationAccountID,
			&payment.date); err != nil {
			return nil, fmt.Errorf("failed to scan a payment for posting: %w", err)
		}
		payments = append(payments, payment)
	}
	return payments, rows.Err()
}

// postAccountPayment builds and posts the balanced account.move action_post
// creates for one payment, then links it back on the payment. The reference
// builds two lines: the outstanding account takes the liquidity side (debit for
// an inbound payment, credit for an outbound one) and the destination account
// takes the counterpart. godo has no other payment side effects, so this stops
// at the posted entry and state in_process.
func postAccountPayment(ctx context.Context, pool *db.Pool, reg *registry.Registry, payment accountPaymentForPost) error {
	amount := roundCurrency(payment.amount)
	number, err := sequence.NewSequenceService(pool).NextByCode(ctx, paymentSequenceCode)
	if err != nil {
		return fmt.Errorf("failed to number the journal entry of payment %d: %w", payment.id, err)
	}
	name := paymentSequenceName(payment.journalCode, number)

	var moveID int64
	err = pool.QueryRow(ctx,
		`INSERT INTO `+accountMoveTable+`
		 (name, date, ref, state, move_type, journal_id, partner_id, amount_total, company_id, payment_state, amount_residual)
		 VALUES ($1, $2, NULL, 'posted', 'entry', $3, $4, $5, $6, 'not_paid', 0)
		 RETURNING id`,
		name, payment.date, payment.journalID, nullInt64Value(payment.partnerID), amount,
		nullInt64Value(payment.companyID)).Scan(&moveID)
	if err != nil {
		return fmt.Errorf("failed to create the journal entry of payment %d: %w", payment.id, err)
	}

	// The liquidity line always exists; the destination line does not when the
	// chart cannot resolve the partner's account, which is a data problem the
	// reference also leaves for reconciliation.
	if err := insertPaymentMoveLine(ctx, pool, moveID, payment, payment.outstandingAccountID, liquiditySide(payment.paymentType, amount)); err != nil {
		return err
	}
	if payment.destinationAccountID.Valid {
		if err := insertPaymentMoveLine(ctx, pool, moveID, payment, payment.destinationAccountID, counterpartSide(payment.paymentType, amount)); err != nil {
			return err
		}
	}

	if _, err := pool.Exec(ctx,
		`UPDATE `+accountPaymentTable+` SET move_id = $1, state = 'in_process', write_date = CURRENT_TIMESTAMP WHERE id = $2`,
		moveID, payment.id); err != nil {
		return fmt.Errorf("failed to link the journal entry to payment %d: %w", payment.id, err)
	}
	return nil
}

// insertPaymentMoveLine writes one side of the payment's journal entry.
func insertPaymentMoveLine(ctx context.Context, pool *db.Pool, moveID int64, payment accountPaymentForPost, accountID sql.NullInt64, debitCredit [2]float64) error {
	if _, err := pool.Exec(ctx,
		`INSERT INTO `+accountMoveLineTable+`
		 (move_id, account_id, partner_id, name, debit, credit, date, company_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		moveID, accountID.Int64, nullInt64Value(payment.partnerID), paymentLineLabel,
		debitCredit[0], debitCredit[1], payment.date, nullInt64Value(payment.companyID)); err != nil {
		return fmt.Errorf("failed to create a line of the journal entry of payment %d: %w", payment.id, err)
	}
	return nil
}

// liquiditySide is the outstanding account's debit/credit for a payment
// direction: an inbound payment debits the outstanding receipts account, an
// outbound payment credits the outstanding payments account.
func liquiditySide(paymentType string, amount float64) [2]float64 {
	if paymentType == "outbound" {
		return [2]float64{0, amount}
	}
	return [2]float64{amount, 0}
}

// counterpartSide is the destination account's debit/credit, the reverse of
// the liquidity side.
func counterpartSide(paymentType string, amount float64) [2]float64 {
	if paymentType == "outbound" {
		return [2]float64{amount, 0}
	}
	return [2]float64{0, amount}
}

// paymentSequenceName builds the reference's payment journal entry name form,
// P<journal code>/<sequence number>.
func paymentSequenceName(journalCode, number string) string {
	if journalCode == "" {
		return "P" + number
	}
	return "P" + journalCode + "/" + number
}

// writeAccountPaymentState stores a payment state directly. state is a readonly
// registry field (the reference marks it so), and operations.Write drops
// readonly values, so the lifecycle methods write it with SQL.
func writeAccountPaymentState(ctx context.Context, pool *db.Pool, ids []int64, state string) error {
	if _, err := pool.Exec(ctx,
		`UPDATE `+accountPaymentTable+` SET state = $1, write_date = CURRENT_TIMESTAMP WHERE id = ANY($2)`,
		state, ids); err != nil {
		return fmt.Errorf("failed to write payment state %q: %w", state, err)
	}
	return nil
}

// nullInt64Value returns the value behind a nullable id, or nil so the INSERT
// stores NULL.
func nullInt64Value(value sql.NullInt64) interface{} {
	if value.Valid {
		return value.Int64
	}
	return nil
}

// registerAccountPaymentUnlinkPostDelete wires account.payment's unlink so
// deleting a payment does not leave its journal entry behind. The reference
// drafts the move and then unlinks it (the payment's move_id is cleared by the
// FK); godo's move_id FK only sets NULL, so the pre-delete step captures and
// drafts the linked moves and the post-delete step deletes them (their lines
// cascade). The reference refuses to delete a payment that is not draft or
// canceled; that guard is not modelled here.
func registerAccountPaymentUnlinkPostDelete() {
	operations.RegisterUnlinkPostDelete(accountPaymentModel,
		func(ctx context.Context, pool *db.Pool, _ *registry.Registry, ids []int64) (interface{}, error) {
			moveIDs, err := accountPaymentMoveIDs(ctx, pool, ids)
			if err != nil {
				return nil, err
			}
			if len(moveIDs) > 0 {
				if _, err := pool.Exec(ctx,
					`UPDATE `+accountMoveTable+` SET state = 'draft', write_date = CURRENT_TIMESTAMP WHERE id = ANY($1)`,
					moveIDs); err != nil {
					return nil, fmt.Errorf("failed to reset payment journal entries to draft: %w", err)
				}
			}
			return moveIDs, nil
		},
		func(ctx context.Context, pool *db.Pool, _ *registry.Registry, ids []int64, pre interface{}) error {
			moveIDs, ok := pre.([]int64)
			if !ok || len(moveIDs) == 0 {
				return nil
			}
			if _, err := pool.Exec(ctx, `DELETE FROM `+accountMoveTable+` WHERE id = ANY($1)`, moveIDs); err != nil {
				return fmt.Errorf("failed to delete the journal entries of deleted payments: %w", err)
			}
			return nil
		})
}

// accountPaymentMoveIDs reads the distinct journal entry ids linked to the
// given payments, ignoring unposted payments that carry none.
func accountPaymentMoveIDs(ctx context.Context, pool *db.Pool, ids []int64) ([]int64, error) {
	rows, err := pool.Query(ctx,
		`SELECT DISTINCT move_id FROM `+accountPaymentTable+` WHERE id = ANY($1) AND move_id IS NOT NULL`, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to read the journal entries of payments: %w", err)
	}
	defer rows.Close()
	var moveIDs []int64
	for rows.Next() {
		var moveID int64
		if err := rows.Scan(&moveID); err != nil {
			return nil, fmt.Errorf("failed to scan a payment journal entry id: %w", err)
		}
		moveIDs = append(moveIDs, moveID)
	}
	return moveIDs, rows.Err()
}
