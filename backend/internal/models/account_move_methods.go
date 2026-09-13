package models

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/sequence"
)

const (
	// onlyDraftJournalEntriesMessage is the reference's UserError from
	// account.move.button_cancel when a move cannot be cancelled because it is
	// not a draft (already cancelled).
	onlyDraftJournalEntriesMessage = "Only draft journal entries can be cancelled."
	// entryMustBeDraftMessage is the reference's _post UserError for a move
	// that is already posted or cancelled. It embeds the move's name and id.
	entryMustBeDraftMessage = "The entry %s (id %d) must be in draft."
	// entryNotBalancedMessage is the reference's _check_balanced UserError.
	entryNotBalancedMessage = "The entry is not balanced."
	// invoiceSequenceCode is the shared ir_sequence row the reference numbers
	// customer invoices from (account.journal's default sequence code).
	invoiceSequenceCode = "account.invoice"
)

// registerAccountMovePostMethods registers account.move.action_post, the step
// that turns the draft customer invoice sale.advance.payment.inv builds into a
// posted one. The reference's action_post runs _post(soft=False): it validates
// that the move is a draft, that it is balanced, stamps invoice_date with today
// when it is empty, assigns the journal's sequence number and writes
// state 'posted'. godo models none of the payment/reconciliation/tax/bookkeeping
// side effects, so posting here only covers that state transition plus the
// numbering, invoice date and the computed payment_state / amount_residual.
func registerAccountMovePostMethods(dbPool *db.Pool, reg *registry.Registry) {
	if reg == nil || !reg.Exists(accountMoveModel) {
		return
	}
	methodRegistry := registry.GetMethodRegistry()
	methodRegistry.Register(accountMoveModel, "action_post", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return false, nil
		}
		pool := poolFor(ctx, dbPool)
		moves, err := loadAccountMovesForPost(ctx, pool, ids)
		if err != nil {
			return nil, err
		}
		if len(moves) != len(ids) {
			return nil, &operations.ClassifiedError{
				Class:   operations.OdooUserError,
				Message: "Record does not exist or has been deleted.",
			}
		}
		// _post collects its validation messages and raises them together, so
		// the draft check runs before any write and before the balance check.
		for _, move := range moves {
			if move.state != "draft" {
				return nil, &operations.ClassifiedError{
					Class:   operations.OdooUserError,
					Message: fmt.Sprintf(entryMustBeDraftMessage, move.name, move.id),
				}
			}
		}
		for _, move := range moves {
			debits, credits, err := accountMoveDebitCredit(ctx, pool, move.id)
			if err != nil {
				return nil, err
			}
			if balanceErr := accountMoveBalanceError(debits, credits); balanceErr != nil {
				return nil, balanceErr
			}
		}
		for _, move := range moves {
			if err := postAccountMove(ctx, pool, reg, move); err != nil {
				return nil, err
			}
		}
		// action_post returns False; the reference's only non-False result is
		// the abnormal-amount wizard, which godo does not model.
		return false, nil
	})
}

// accountMoveForPost is the subset of account.move fields action_post needs.
type accountMoveForPost struct {
	id          int64
	name        string
	state       string
	moveType    string
	invoiceDate string
	amountTotal float64
	journalCode string
}

// loadAccountMovesForPost reads the fields action_post validates and writes. A
// missing id contributes no row, so the caller can compare the length with the
// request.
func loadAccountMovesForPost(ctx context.Context, pool *db.Pool, ids []int64) ([]accountMoveForPost, error) {
	rows, err := pool.Query(ctx,
		`SELECT m.id, COALESCE(m.name, ''), m.state, COALESCE(m.move_type, ''),
		        COALESCE(m.invoice_date::text, ''), COALESCE(m.amount_total, 0)::float8,
		        COALESCE(j.code, '')
		 FROM `+accountMoveTable+` m
		 LEFT JOIN account_journal j ON j.id = m.journal_id
		 WHERE m.id = ANY($1)
		 ORDER BY m.id`, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to read journal entries for posting: %w", err)
	}
	defer rows.Close()
	var moves []accountMoveForPost
	for rows.Next() {
		var move accountMoveForPost
		if err := rows.Scan(&move.id, &move.name, &move.state, &move.moveType,
			&move.invoiceDate, &move.amountTotal, &move.journalCode); err != nil {
			return nil, fmt.Errorf("failed to scan a journal entry for posting: %w", err)
		}
		moves = append(moves, move)
	}
	return moves, rows.Err()
}

// accountMoveBalanceError classifies a move's debit/credit totals. It returns
// the reference's UserError when they do not match to the cent.
func accountMoveBalanceError(debits, credits float64) error {
	if roundCurrency(debits) != roundCurrency(credits) {
		return &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: entryNotBalancedMessage,
		}
	}
	return nil
}

// accountMoveDebitCredit sums a move's line debits and credits.
func accountMoveDebitCredit(ctx context.Context, pool *db.Pool, moveID int64) (float64, float64, error) {
	var debits, credits float64
	err := pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(debit), 0)::float8, COALESCE(SUM(credit), 0)::float8
		 FROM `+accountMoveLineTable+` WHERE move_id = $1`, moveID).Scan(&debits, &credits)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to total the lines of journal entry %d: %w", moveID, err)
	}
	return debits, credits, nil
}

// postAccountMove performs the state transition action_post does for one move:
// number an unnamed move from the journal's sequence, stamp invoice_date with
// today when the draft left it empty, expose the unpaid amount and write state
// 'posted'.
func postAccountMove(ctx context.Context, pool *db.Pool, reg *registry.Registry, move accountMoveForPost) error {
	values := map[string]interface{}{
		"state": "posted",
	}
	// The reference sets invoice_date only for invoices, and only when the
	// draft did not carry one.
	if move.invoiceDate == "" && isInvoiceMoveType(move.moveType) {
		values["invoice_date"] = time.Now().UTC().Format("2006-01-02")
	}
	// The reference numbers an unnamed move from its journal's sequence; a move
	// that already carries a name keeps it. sale.advance.payment.inv leaves the
	// draft at '/'.
	if move.name == "" || move.name == "/" {
		number, err := sequence.NewSequenceService(pool).NextByCode(ctx, invoiceSequenceCode)
		if err != nil {
			return fmt.Errorf("failed to number journal entry %d: %w", move.id, err)
		}
		values["name"] = accountMoveSequenceName(move.journalCode, number)
	}
	if err := operations.Write(ctx, pool, reg, nil, nil, accountMoveModel, accountMoveTable,
		[]int64{move.id}, values); err != nil {
		return fmt.Errorf("failed to post journal entry %d: %w", move.id, err)
	}
	// payment_state and amount_residual are computed fields the reference marks
	// readonly, and operations.Write drops readonly values. Store them with the
	// same SQL write. With no reconciliation modelled the whole total is still
	// due, so the residual is the invoice total.
	if _, err := pool.Exec(ctx,
		`UPDATE `+accountMoveTable+` SET payment_state = $1, amount_residual = $2, write_date = CURRENT_TIMESTAMP WHERE id = $3`,
		"not_paid", move.amountTotal, move.id); err != nil {
		return fmt.Errorf("failed to store the payment state of journal entry %d: %w", move.id, err)
	}
	// Posting does not change whether a line counts as invoiced (draft and
	// posted are both non-cancelled), but it is a state change on the move, so
	// the order lines it is linked to are recomputed from their invoice lines.
	return recomputeSaleLineQtyInvoicedForMoves(ctx, pool, []int64{move.id})
}

// isInvoiceMoveType reports whether a move type is one of the reference's
// invoice documents, the only ones _post stamps invoice_date for.
func isInvoiceMoveType(moveType string) bool {
	switch moveType {
	case "out_invoice", "in_invoice", "out_refund", "in_refund":
		return true
	default:
		return false
	}
}

// accountMoveSequenceName builds the reference's journal-sequence form of a
// move name, "<journal code>/<sequence number>". The journal code is omitted
// when empty so a chartless journal still yields the sequence number.
func accountMoveSequenceName(journalCode, number string) string {
	if journalCode == "" {
		return number
	}
	return journalCode + "/" + number
}

// registerAccountMoveCancelMethods registers account.move.button_cancel, the
// method the reference's sale.order._action_cancel calls on each draft invoice
// before writing the order's state. The reference resets a posted move to draft
// first (button_draft), then cancels every move that is a draft and raises its
// UserError for anything else (an already cancelled move). Selecting the drafts
// is otherwise the caller's job, exactly as it is for the reference's
// _action_cancel.
func registerAccountMoveCancelMethods(dbPool *db.Pool, reg *registry.Registry) {
	if reg == nil || !reg.Exists(accountMoveModel) {
		return
	}
	methodRegistry := registry.GetMethodRegistry()
	methodRegistry.Register(accountMoveModel, "button_cancel", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return true, nil
		}
		pool := poolFor(ctx, dbPool)
		states, err := accountMoveStates(ctx, pool, ids)
		if err != nil {
			return nil, err
		}
		if len(states) != len(ids) {
			return nil, &operations.ClassifiedError{
				Class:   operations.OdooUserError,
				Message: "Record does not exist or has been deleted.",
			}
		}
		for i, state := range states {
			if state == "posted" {
				if err := resetAccountMoveToDraft(ctx, pool, reg, ids[i]); err != nil {
					return nil, err
				}
				continue
			}
			if state != "draft" {
				return nil, &operations.ClassifiedError{
					Class:   operations.OdooUserError,
					Message: onlyDraftJournalEntriesMessage,
				}
			}
		}
		if err := cancelAccountMoves(ctx, pool, reg, ids); err != nil {
			return nil, err
		}
		// The reference's button_cancel ends with a write and returns None,
		// which reaches a JSON-RPC caller as null.
		return nil, nil
	})
}

// resetAccountMoveToDraft is the state write of the reference's button_draft.
// godo models none of the reconciliation or attachment work that path also
// does, only the reset that lets button_cancel accept a posted move.
func resetAccountMoveToDraft(ctx context.Context, pool *db.Pool, reg *registry.Registry, id int64) error {
	if err := operations.Write(ctx, pool, reg, nil, nil, accountMoveModel, accountMoveTable,
		[]int64{id}, map[string]interface{}{"state": "draft"}); err != nil {
		return fmt.Errorf("failed to reset journal entry %d to draft: %w", id, err)
	}
	return nil
}

// cancelAccountMoves writes state 'cancel' on the given journal entries. It is
// the state write at the end of the reference's button_cancel, shared by the
// registered method and the sale order cancel path.
func cancelAccountMoves(ctx context.Context, pool *db.Pool, reg *registry.Registry, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	if err := operations.Write(ctx, pool, reg, nil, nil, accountMoveModel, accountMoveTable, ids,
		map[string]interface{}{"state": "cancel"}); err != nil {
		return fmt.Errorf("failed to cancel journal entries: %w", err)
	}
	// A cancelled invoice no longer counts as invoiced, so the order lines it
	// is linked to are recomputed from their remaining non-cancelled invoice
	// lines. This replaces the wholesale reset the order-cancel path used to do.
	return recomputeSaleLineQtyInvoicedForMoves(ctx, pool, ids)
}

// accountMoveStates reads the state of each id. A missing id contributes no
// row, so the caller can compare the length with the request.
func accountMoveStates(ctx context.Context, pool *db.Pool, ids []int64) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT state FROM `+accountMoveTable+` WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to read journal entry states: %w", err)
	}
	defer rows.Close()
	var states []string
	for rows.Next() {
		var state sql.NullString
		if err := rows.Scan(&state); err != nil {
			return nil, fmt.Errorf("failed to scan journal entry state: %w", err)
		}
		states = append(states, state.String)
	}
	return states, rows.Err()
}
