package models

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

const (
	accountPaymentRegisterModel = "account.payment.register"
	accountPaymentRegisterTable = "account_payment_register"
)

// registerAccountPaymentRegisterMethods wires the account.payment.register
// wizard's action_create_payments. The web client opens the transient wizard
// from an invoice with context active_model=account.move and active_ids=[the
// invoice], fills payment_date / journal_id / amount, then calls this method.
// It creates and posts an account.payment for each invoice in context, links
// the invoice's receivable line to the payment's counterpart line with an
// account.partial.reconcile row, recomputes the invoice's amount_residual /
// payment_state and the payment's state, and returns the payment's act_window
// action, as the reference does.
func registerAccountPaymentRegisterMethods(dbPool *db.Pool, reg *registry.Registry) {
	if reg == nil || !reg.Exists(accountPaymentRegisterModel) {
		return
	}
	methodRegistry := registry.GetMethodRegistry()
	methodRegistry.Register(accountPaymentRegisterModel, "action_create_payments",
		func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			if len(ids) == 0 {
				return nil, nil
			}
			pool := poolFor(ctx, dbPool)
			wizardID := ids[0]
			wizard, ok, err := loadPaymentRegister(ctx, pool, wizardID)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, &operations.ClassifiedError{
					Class:   operations.OdooUserError,
					Message: "Record does not exist or has been deleted.",
				}
			}
			invoiceIDs := operations.ContextActiveIDs(kwargs)
			if operations.ContextActiveModel(kwargs) != accountMoveModel {
				invoiceIDs = nil
			}
			if len(invoiceIDs) == 0 {
				return nil, &operations.ClassifiedError{
					Class:   operations.OdooUserError,
					Message: "No invoice to register a payment for.",
				}
			}

			var lastPaymentID int64
			// A wizard amount covers the invoices in context; when the caller
			// left it empty each invoice is settled for what it still owes.
			remaining := wizard.amount
			for _, invoiceID := range invoiceIDs {
				invoice, ok, err := loadInvoiceForRegister(ctx, pool, invoiceID)
				if err != nil {
					return nil, err
				}
				if !ok {
					continue
				}
				paymentType, partnerType := paymentDirectionForMoveType(invoice.moveType)
				if paymentType == "" {
					return nil, &operations.ClassifiedError{
						Class:   operations.OdooUserError,
						Message: "You can only register payments for invoices.",
					}
				}
				amount := remaining
				if amount <= 0 {
					amount = invoice.amountResidual
					if amount <= 0 {
						amount = invoice.amountTotal
					}
				}
				if invoice.amountResidual > 0 && amount > invoice.amountResidual {
					amount = invoice.amountResidual
				}
				if amount <= 0 {
					continue
				}
				journalID := wizard.journalID
				if !journalID.Valid {
					if err := pool.QueryRow(ctx,
						`SELECT id FROM account_journal WHERE type IN ('bank', 'cash') ORDER BY id LIMIT 1`).Scan(&journalID.Int64); err == nil {
						journalID.Valid = true
					}
				}
				if !journalID.Valid {
					return nil, &operations.ClassifiedError{
						Class:   operations.OdooUserError,
						Message: "Please set a journal on the payment.",
					}
				}
				companyID := invoice.companyID
				if !companyID.Valid {
					if err := pool.QueryRow(ctx,
						`SELECT company_id FROM account_journal WHERE id = $1`, journalID.Int64).Scan(&companyID.Int64); err == nil {
						companyID.Valid = true
					}
				}
				outstandingCode := "101403"
				if paymentType == "outbound" {
					outstandingCode = "101404"
				}
				destinationAccountID, ok := receivableAccountForMove(ctx, pool, invoiceID)
				if !ok {
					destinationAccountID = resolveAccountIDByCode(ctx, pool, outstandingCode)
				}
				paymentID, err := insertRegisteredPayment(ctx, pool, registeredPayment{
					journalID:            journalID.Int64,
					companyID:            companyID,
					partnerID:            invoice.partnerID,
					paymentType:          paymentType,
					partnerType:          partnerType,
					amount:               amount,
					outstandingAccountID: resolveAccountIDByCode(ctx, pool, outstandingCode),
					destinationAccountID: destinationAccountID,
					date:                 wizard.paymentDate,
				})
				if err != nil {
					return nil, err
				}
				payment, ok, err := loadPaymentForRegister(ctx, pool, paymentID)
				if err != nil {
					return nil, err
				}
				if !ok {
					return nil, fmt.Errorf("registered payment %d disappeared before posting", paymentID)
				}
				if err := postAccountPayment(ctx, pool, reg, payment); err != nil {
					return nil, err
				}
				var paymentMoveID int64
				if err := pool.QueryRow(ctx,
					`SELECT COALESCE(move_id, 0) FROM `+accountPaymentTable+` WHERE id = $1`, paymentID).Scan(&paymentMoveID); err != nil {
					return nil, fmt.Errorf("failed to read the journal entry of payment %d: %w", paymentID, err)
				}
				if _, err := reconcileInvoiceWithPayment(ctx, pool, invoiceID, paymentMoveID, amount); err != nil {
					return nil, err
				}
				if err := recomputeMovePaymentStates(ctx, pool, []int64{invoiceID, paymentMoveID}); err != nil {
					return nil, err
				}
				if err := recomputePaymentStatesForPayments(ctx, pool, []int64{paymentID}); err != nil {
					return nil, err
				}
				lastPaymentID = paymentID
				if remaining > 0 {
					remaining = roundCurrency(remaining - amount)
				}
			}
			if lastPaymentID == 0 {
				return nil, &operations.ClassifiedError{
					Class:   operations.OdooUserError,
					Message: "No invoice to register a payment for.",
				}
			}
			// The reference returns the payment's act_window action.
			return map[string]interface{}{
				"type":      "ir.actions.act_window",
				"res_model": accountPaymentModel,
				"res_id":    lastPaymentID,
				"view_mode": "form",
				"target":    "current",
			}, nil
		})
}

// paymentRegisterForCreate is the subset of account.payment.register the
// action reads.
type paymentRegisterForCreate struct {
	id          int64
	paymentDate string
	journalID   sql.NullInt64
	amount      float64
}

// loadPaymentRegister reads one wizard record.
func loadPaymentRegister(ctx context.Context, pool *db.Pool, id int64) (paymentRegisterForCreate, bool, error) {
	var wizard paymentRegisterForCreate
	err := pool.QueryRow(ctx,
		`SELECT id, COALESCE(payment_date::text, ''), journal_id, COALESCE(amount, 0)::float8
		 FROM `+accountPaymentRegisterTable+` WHERE id = $1`, id).
		Scan(&wizard.id, &wizard.paymentDate, &wizard.journalID, &wizard.amount)
	if err == sql.ErrNoRows {
		return wizard, false, nil
	}
	if err != nil {
		return wizard, false, fmt.Errorf("failed to read the payment register wizard %d: %w", id, err)
	}
	return wizard, true, nil
}

// invoiceForRegister is the subset of account.move the wizard needs.
type invoiceForRegister struct {
	id             int64
	moveType       string
	state          string
	partnerID      sql.NullInt64
	companyID      sql.NullInt64
	amountResidual float64
	amountTotal    float64
}

// loadInvoiceForRegister reads one invoice record.
func loadInvoiceForRegister(ctx context.Context, pool *db.Pool, id int64) (invoiceForRegister, bool, error) {
	var invoice invoiceForRegister
	err := pool.QueryRow(ctx,
		`SELECT id, COALESCE(move_type, ''), COALESCE(state, ''), partner_id, company_id,
		        COALESCE(amount_residual, 0)::float8, COALESCE(amount_total, 0)::float8
		 FROM `+accountMoveTable+` WHERE id = $1`, id).
		Scan(&invoice.id, &invoice.moveType, &invoice.state, &invoice.partnerID, &invoice.companyID,
			&invoice.amountResidual, &invoice.amountTotal)
	if err == sql.ErrNoRows {
		return invoice, false, nil
	}
	if err != nil {
		return invoice, false, fmt.Errorf("failed to read invoice %d for the register wizard: %w", id, err)
	}
	return invoice, true, nil
}

// paymentDirectionForMoveType maps an invoice's move type to the payment
// direction and counterpart kind the reference derives: a customer invoice is
// an inbound payment from a customer, a customer refund an outbound payment to
// one, a vendor bill an outbound payment to a supplier and a vendor refund an
// inbound payment from one.
func paymentDirectionForMoveType(moveType string) (string, string) {
	switch moveType {
	case "out_invoice":
		return "inbound", "customer"
	case "out_refund":
		return "outbound", "customer"
	case "in_invoice":
		return "outbound", "supplier"
	case "in_refund":
		return "inbound", "supplier"
	default:
		return "", ""
	}
}

// registeredPayment carries the values the wizard inserts for one payment.
type registeredPayment struct {
	journalID            int64
	companyID            sql.NullInt64
	partnerID            sql.NullInt64
	paymentType          string
	partnerType          string
	amount               float64
	outstandingAccountID int64
	destinationAccountID int64
	date                 string
}

// insertRegisteredPayment creates the draft account.payment the wizard will
// post. action_post then fills the outstanding/destination move lines and the
// journal entry.
func insertRegisteredPayment(ctx context.Context, pool *db.Pool, payment registeredPayment) (int64, error) {
	date := payment.date
	if date == "" {
		date = time.Now().UTC().Format("2006-01-02")
	}
	var paymentID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO `+accountPaymentTable+`
		 (move_id, journal_id, company_id, partner_id, partner_type, payment_type, amount,
		  outstanding_account_id, destination_account_id, date, state)
		 VALUES (NULL, $1, $2, $3, $4, $5, $6, $7, $8, $9, 'draft')
		 RETURNING id`,
		payment.journalID, nullInt64Value(payment.companyID), nullInt64Value(payment.partnerID),
		payment.partnerType, payment.paymentType, roundCurrency(payment.amount),
		nullableID(payment.outstandingAccountID), nullableID(payment.destinationAccountID), date).Scan(&paymentID); err != nil {
		return 0, fmt.Errorf("failed to create the registered payment: %w", err)
	}
	return paymentID, nil
}

// loadPaymentForRegister reads the payment shape postAccountPayment expects.
func loadPaymentForRegister(ctx context.Context, pool *db.Pool, id int64) (accountPaymentForPost, bool, error) {
	payments, err := loadAccountPaymentsForPost(ctx, pool, []int64{id})
	if err != nil {
		return accountPaymentForPost{}, false, err
	}
	if len(payments) != 1 {
		return accountPaymentForPost{}, false, nil
	}
	return payments[0], true, nil
}

// receivableAccountForMove returns the account of a move's first
// receivable/payable line, the account a payment countersigns it on.
func receivableAccountForMove(ctx context.Context, pool *db.Pool, moveID int64) (int64, bool) {
	var accountID int64
	err := pool.QueryRow(ctx,
		`SELECT l.account_id
		 FROM `+accountMoveLineTable+` l
		 JOIN account_account a ON a.id = l.account_id
		 WHERE l.move_id = $1 AND a.internal_type IN ('asset_receivable', 'liability_payable')
		 ORDER BY l.id LIMIT 1`, moveID).Scan(&accountID)
	if err != nil {
		return 0, false
	}
	return accountID, true
}

// resolveAccountIDByCode resolves an account by its chart code; godo's codes
// are unique per company. It is the payment-side stand-in for the reference's
// payment method line, which godo does not model.
func resolveAccountIDByCode(ctx context.Context, pool *db.Pool, code string) int64 {
	var id int64
	if err := pool.QueryRow(ctx,
		`SELECT id FROM account_account WHERE code = $1 ORDER BY id LIMIT 1`, code).Scan(&id); err != nil {
		return 0
	}
	return id
}

// nullableID returns id as an interface, or nil for 0 so the INSERT stores NULL.
func nullableID(id int64) interface{} {
	if id == 0 {
		return nil
	}
	return id
}
