package models

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/jackc/pgx/v5"
)

const (
	saleWizardModel    = "sale.advance.payment.inv"
	saleWizardTable    = "sale_advance_payment_inv"
	saleOrderLineModel = "sale.order.line"
	saleOrderLineTable = "sale_order_line"
	saleOrderTable     = "sale_order"

	// saleWizardSaleOrderRelTable is the junction the reference uses for
	// sale.advance.payment.inv.sale_order_ids
	// (sale_advance_payment_inv_sale_order_rel, columns
	// sale_advance_payment_inv_id and sale_order_id).
	saleWizardSaleOrderRelTable = "sale_advance_payment_inv_sale_order_rel"

	accountMoveModel     = "account.move"
	accountMoveTable     = "account_move"
	accountMoveLineModel = "account.move.line"
	accountMoveLineTable = "account_move_line"
)

// registerSaleInvoiceMethods implements the invoice step of the sale
// lifecycle: the sale.advance.payment.inv wizard's create_invoices creates one
// draft customer invoice for a confirmed order's product lines and records the
// invoiced quantity on the order lines.
//
// The reference builds that invoice through sale.order._create_invoices:
// one account.move (move_type out_invoice, state draft, name "/",
// invoice_date False) with the order's name as invoice_origin, the order
// partner, the totals, and one account.move.line per invoiceable order line
// carrying product_id, quantity and price_unit. Each invoice line also carries
// the order line's taxes (ACC-TAX-003), so the invoice recomputes its
// amount_tax from them; godo posts no separate tax or receivable-total line,
// which stays a recorded divergence. Each product line is credited with its
// own subtotal, and the invoice is balanced by the reference's payment-term
// line -- a receivable-account line debiting the product credits -- so the
// move's debits equal its credits.
//
// qty_invoiced is the stored counterpart on sale.order.line that
// invoice_status reads. It is not bumped in place: each invoice line is linked
// to its order line through sale_order_line_invoice_rel and qty_invoiced is
// recomputed from the linked non-cancelled invoice lines, so cancelling the
// invoice later drops the quantity again.
func registerSaleInvoiceMethods(dbPool *db.Pool, reg *registry.Registry) {
	if reg == nil || !reg.Exists(saleWizardModel) || !reg.Exists(accountMoveModel) ||
		!reg.Exists(accountMoveLineModel) || !reg.Exists(saleOrderLineModel) {
		return
	}
	methodRegistry := registry.GetMethodRegistry()

	methodRegistry.Register(saleWizardModel, "create_invoices", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		pool := poolFor(ctx, dbPool)
		for _, id := range ids {
			if err := createInvoiceFromWizard(ctx, pool, reg, id); err != nil {
				return nil, err
			}
		}
		return true, nil
	})
}

// createInvoiceFromWizard turns one wizard record into a draft customer
// invoice for each of the sale orders it links. The reference wizard carries
// sale_order_ids as a many2many because it can invoice several orders at once,
// and create_invoices loops over them; godo reads the junction rows rather
// than a single order.
func createInvoiceFromWizard(ctx context.Context, pool *db.Pool, reg *registry.Registry, wizardID int64) error {
	var method sql.NullString
	err := pool.QueryRow(ctx,
		`SELECT advance_payment_method FROM `+saleWizardTable+` WHERE id = $1`,
		wizardID).Scan(&method)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("sale.advance.payment.inv record %d does not exist", wizardID)
	}
	if err != nil {
		return fmt.Errorf("failed to load sale.advance.payment.inv %d: %w", wizardID, err)
	}
	if method.Valid && method.String != "" && method.String != "delivered" {
		return fmt.Errorf("advance_payment_method %q is not supported; only the regular invoice (delivered) is modelled", method.String)
	}

	orderIDs, err := loadWizardSaleOrderIDs(ctx, pool, wizardID)
	if err != nil {
		return err
	}
	if len(orderIDs) == 0 {
		return fmt.Errorf("sale.advance.payment.inv %d has no sale order", wizardID)
	}
	for _, orderID := range orderIDs {
		if err := createInvoiceForOrder(ctx, pool, reg, orderID); err != nil {
			return err
		}
	}
	return nil
}

// loadWizardSaleOrderIDs reads the orders a wizard is linked to through the
// reference's junction table, in a stable order.
func loadWizardSaleOrderIDs(ctx context.Context, pool *db.Pool, wizardID int64) ([]int64, error) {
	rows, err := pool.Query(ctx,
		`SELECT sale_order_id FROM `+saleWizardSaleOrderRelTable+` WHERE sale_advance_payment_inv_id = $1 ORDER BY sale_order_id`,
		wizardID)
	if err != nil {
		return nil, fmt.Errorf("failed to load the sale orders of sale.advance.payment.inv %d: %w", wizardID, err)
	}
	defer rows.Close()
	var orderIDs []int64
	for rows.Next() {
		var orderID int64
		if err := rows.Scan(&orderID); err != nil {
			return nil, fmt.Errorf("failed to scan a sale order of sale.advance.payment.inv %d: %w", wizardID, err)
		}
		orderIDs = append(orderIDs, orderID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read the sale orders of sale.advance.payment.inv %d: %w", wizardID, err)
	}
	return orderIDs, nil
}

// createInvoiceForOrder creates the draft invoice for one order the wizard
// links.
func createInvoiceForOrder(ctx context.Context, pool *db.Pool, reg *registry.Registry, orderID int64) error {
	order, err := loadSaleOrderForInvoice(ctx, pool, orderID)
	if err != nil {
		return err
	}
	// Only a confirmed order has a quantity to invoice, and each line invoices
	// only what is still open (ordered minus already invoiced, the reference's
	// qty_to_invoice for invoice_policy 'order'). With nothing left the
	// reference raises its no-invoiceable-line UserError instead of creating an
	// empty or duplicate invoice.
	var lines []saleOrderLineForInvoice
	if order.state == "sale" {
		if lines, err = loadInvoiceableOrderLines(ctx, pool, orderID); err != nil {
			return err
		}
	}
	if len(lines) == 0 {
		return &operations.ClassifiedError{Class: operations.OdooUserError, Message: noInvoiceableLineMessage}
	}

	journalID, err := firstAccountID(ctx, pool,
		`SELECT id FROM account_journal WHERE type = 'sale' ORDER BY id LIMIT 1`)
	if err != nil {
		return err
	}
	if journalID == 0 {
		journalID, err = firstAccountID(ctx, pool, `SELECT id FROM account_journal ORDER BY id LIMIT 1`)
		if err != nil {
			return err
		}
	}
	if journalID == 0 {
		return fmt.Errorf("no journal is configured; the reference requires a sales journal to invoice sale order %d", orderID)
	}

	// The product line's account is the sale journal's default account, which
	// is where the reference's chart points customer-invoice income, before any
	// fallback.
	incomeAccountID, err := firstAccountID(ctx, pool,
		fmt.Sprintf(`SELECT default_account_id FROM account_journal WHERE id = %d AND default_account_id IS NOT NULL`, journalID))
	if err != nil {
		return err
	}
	if incomeAccountID == 0 {
		incomeAccountID, err = firstAccountID(ctx, pool,
			`SELECT id FROM account_account WHERE account_type = 'income' ORDER BY id LIMIT 1`)
		if err != nil {
			return err
		}
	}
	if incomeAccountID == 0 {
		incomeAccountID, err = firstAccountID(ctx, pool, `SELECT id FROM account_account ORDER BY id LIMIT 1`)
		if err != nil {
			return err
		}
	}
	if incomeAccountID == 0 {
		return fmt.Errorf("no income account is configured; the reference requires one to invoice sale order %d", orderID)
	}

	// The payment-term line lands on the customer's receivable account, the
	// account the reference's res.partner.property_account_receivable_id
	// points at. godo has no partner property, so it takes the first
	// receivable account. account_type now carries the reference's own
	// account_type vocabulary (APP-ACC-001q), so the single value is enough.
	receivableAccountID, err := firstAccountID(ctx, pool,
		`SELECT id FROM account_account WHERE account_type = 'asset_receivable' ORDER BY id LIMIT 1`)
	if err != nil {
		return err
	}
	if receivableAccountID == 0 {
		return fmt.Errorf("no receivable account is configured; the reference requires one to invoice sale order %d", orderID)
	}

	// The invoice header mirrors the reference: the untaxed total is the sum of
	// the lines' rounded subtotals, amount_tax the sum of their percent taxes,
	// and amount_total the two added. The reference also posts a tax line and a
	// receivable line that debits amount_total; godo has no tax display line,
	// so the payment-term line below still debits the product credits (recorded
	// divergence) while the header amounts carry the tax.
	var untaxed, taxTotal float64
	for _, line := range lines {
		subtotal := roundCurrency(line.quantity * line.priceUnit)
		// The reference derives the tax from the rounded line total, so a 15%
		// tax on 31.50 reads 4.73 (36.23 - 31.50) rather than the 4.72 that
		// rounding the float 4.725 directly yields.
		lineTotal := roundCurrency(subtotal + subtotal*line.taxPercent/100)
		untaxed += subtotal
		taxTotal += roundCurrency(lineTotal - subtotal)
	}
	untaxed = roundCurrency(untaxed)
	taxTotal = roundCurrency(taxTotal)
	total := roundCurrency(untaxed + taxTotal)

	today := time.Now().UTC().Format("2006-01-02")
	moveValues := map[string]interface{}{
		"name":           "/",
		"date":           today,
		"move_type":      "out_invoice",
		"state":          "draft",
		"journal_id":     journalID,
		"invoice_origin": order.name,
		"amount_untaxed": untaxed,
		"amount_tax":     taxTotal,
		"amount_total":   total,
	}
	if order.partnerID != 0 {
		moveValues["partner_id"] = order.partnerID
	}
	if order.companyID != 0 {
		moveValues["company_id"] = order.companyID
	}
	// sale_stock's sale.order._prepare_invoice puts the order's incoterm on the
	// invoice it prepares (invoice_vals['invoice_incoterm_id'] = self.incoterm.id),
	// so the order's pointer, not the company default, is what a sale-order
	// invoice carries. Passing it explicitly is also what stops
	// defaultAccountMoveIncotermValues (APP-ACC-001h) from filling the company
	// default: its chart only fills the field when the caller omitted it.
	if order.incotermID != 0 {
		moveValues["invoice_incoterm_id"] = order.incotermID
	}
	// sale_stock/models/account_move.py overrides account.move's base
	// _compute_incoterm_location (whose body is just `pass`): it maps the
	// invoice lines' sale orders' incoterm_location, takes the first non-empty
	// one and assigns it only when truthy. An invoice built from one order
	// therefore inherits that order's location, and an order with an empty
	// location leaves the invoice's field untouched -- hence the non-empty
	// guard below rather than an unconditional assignment.
	if order.incotermLocation != "" {
		moveValues["incoterm_location"] = order.incotermLocation
	}
	// sale_stock's sale.order._prepare_invoice also sets
	// invoice_vals['delivery_date'] = self.effective_date, so an order whose
	// delivery is already done prepares an invoice dated on that delivery.
	// delivery_date is a Date while effective_date is a Datetime, and both
	// systems keep the timestamp in UTC (measured on the reference:
	// effective_date 2026-09-17 05:55:38 -> delivery_date 2026-09-17), so the
	// date part of the stored timestamp is what the reference stores. An order
	// with no completed delivery leaves the invoice's delivery_date unset.
	if order.effectiveDate.Valid {
		moveValues["delivery_date"] = order.effectiveDate.Time.Format("2006-01-02")
	}

	moveID, err := operations.Create(ctx, pool, reg, nil, nil, accountMoveModel, accountMoveTable, moveValues)
	if err != nil {
		return fmt.Errorf("failed to create the invoice for sale order %d: %w", orderID, err)
	}

	// credited sums the rounded product-line credits, so the payment-term
	// debit matches them to the cent.
	var credited float64
	for _, line := range lines {
		subtotal := roundCurrency(line.quantity * line.priceUnit)
		lineTotal := roundCurrency(subtotal + subtotal*line.taxPercent/100)
		credit := subtotal
		credited += credit
		lineValues := map[string]interface{}{
			"move_id":    moveID,
			"account_id": incomeAccountID,
			"name":       line.description,
			"product_id": line.productID,
			"quantity":   line.quantity,
			"price_unit": line.priceUnit,
			// The income account is credited with the line's own subtotal;
			// the payment-term line below debits the total and balances the
			// move.
			"credit": credit,
			// The reference's account.move.line recomputes these from the
			// copied taxes; this create path passes no recompute manager, so
			// the invoice line carries the same rounded values explicitly,
			// exactly as the move header does.
			"price_subtotal": subtotal,
			"price_total":    lineTotal,
			"display_type":   "product",
			"date":           today,
		}
		if order.partnerID != 0 {
			lineValues["partner_id"] = order.partnerID
		}
		if order.companyID != 0 {
			lineValues["company_id"] = order.companyID
		}
		// The reference copies the order line's taxes onto the invoice line, so
		// the invoice line recomputes its own price_subtotal/price_total from
		// them (account.move.line._compute_amount). Only the percent component
		// moves the amount in godo (ACC-TAX-001); fixed and group taxes are
		// carried but contribute 0.
		if len(line.taxIDs) > 0 {
			taxIDs := make([]interface{}, len(line.taxIDs))
			for i, taxID := range line.taxIDs {
				taxIDs[i] = taxID
			}
			lineValues["tax_ids"] = []interface{}{[]interface{}{6, 0, taxIDs}}
		}
		invoiceLineID, err := operations.Create(ctx, pool, reg, nil, nil, accountMoveLineModel, accountMoveLineTable, lineValues)
		if err != nil {
			return fmt.Errorf("failed to create a line of the invoice for sale order %d: %w", orderID, err)
		}
		// The reference creates the invoice line with sale_line_ids pointing at
		// the order line, so an invoice line's link exists from draft time and
		// sale.order.line.invoice_lines reads it back. qty_invoiced is then
		// recomputed from the linked non-cancelled lines rather than bumped, so
		// a later button_cancel on this invoice can drop the quantity again.
		if _, err := pool.Exec(ctx,
			`INSERT INTO `+saleOrderLineInvoiceRelTable+` (invoice_line_id, order_line_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			invoiceLineID, line.orderLineID); err != nil {
			return fmt.Errorf("failed to link invoice line %d to sale.order.line %d: %w", invoiceLineID, line.orderLineID, err)
		}
		if err := RecomputeSaleLineQtyInvoiced(ctx, pool, line.orderLineID); err != nil {
			return err
		}
	}

	// The reference balances a customer invoice with a payment_term line on
	// the receivable account: it debits the invoice total (amount_total) and
	// carries no product. Without it the debits would not equal the credits.
	paymentTermValues := map[string]interface{}{
		"move_id":      moveID,
		"account_id":   receivableAccountID,
		"debit":        roundCurrency(credited),
		"credit":       0.0,
		"display_type": "payment_term",
		"date":         today,
	}
	if order.partnerID != 0 {
		paymentTermValues["partner_id"] = order.partnerID
	}
	if order.companyID != 0 {
		paymentTermValues["company_id"] = order.companyID
	}
	if _, err := operations.Create(ctx, pool, reg, nil, nil, accountMoveLineModel, accountMoveLineTable, paymentTermValues); err != nil {
		return fmt.Errorf("failed to create the receivable line of the invoice for sale order %d: %w", orderID, err)
	}
	return nil
}

// noInvoiceableLineMessage is the reference's UserError for an order with
// nothing left to invoice (sale.order._nothing_to_invoice_error_message).
const noInvoiceableLineMessage = "There is no invoiceable line. If a product has a Delivered quantities invoicing policy, please make sure that a quantity has been delivered."

type saleOrderForInvoice struct {
	name             string
	state            string
	partnerID        int64
	companyID        int64
	incotermID       int64
	incotermLocation string
	// effectiveDate is sale_stock's completion date of the order's first done
	// customer delivery, the source of the invoice's delivery_date (APP-ACC-001m).
	effectiveDate sql.NullTime
}

func loadSaleOrderForInvoice(ctx context.Context, pool *db.Pool, orderID int64) (saleOrderForInvoice, error) {
	var order saleOrderForInvoice
	err := pool.QueryRow(ctx,
		`SELECT COALESCE(name, ''), COALESCE(state, ''), COALESCE(partner_id, 0), COALESCE(company_id, 0), COALESCE(incoterm_id, 0), COALESCE(incoterm_location, ''), effective_date FROM `+saleOrderTable+` WHERE id = $1`,
		orderID).Scan(&order.name, &order.state, &order.partnerID, &order.companyID, &order.incotermID, &order.incotermLocation, &order.effectiveDate)
	if errors.Is(err, pgx.ErrNoRows) {
		return order, fmt.Errorf("sale order %d does not exist", orderID)
	}
	if err != nil {
		return order, fmt.Errorf("failed to load sale order %d: %w", orderID, err)
	}
	return order, nil
}

type saleOrderLineForInvoice struct {
	orderLineID int64
	productID   int64
	quantity    float64
	priceUnit   float64
	description string
	// taxPercent is the sum of the line's percent taxes; it sizes the invoice
	// header's amount_tax. taxIDs is every tax linked to the line
	// (sale_order_line_account_tax_rel) and is carried onto the invoice line,
	// which recomputes its own price_total from it.
	taxPercent float64
	taxIDs     []int64
}

func loadInvoiceableOrderLines(ctx context.Context, pool *db.Pool, orderID int64) ([]saleOrderLineForInvoice, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, COALESCE(product_id, 0),
		        (COALESCE(product_uom_qty, 0) - COALESCE(qty_invoiced, 0))::float8,
		        COALESCE(price_unit, 0)::float8, COALESCE(name, ''),
		        COALESCE((SELECT SUM(t.amount)
		                  FROM sale_order_line_account_tax_rel rel
		                  JOIN account_tax t ON t.id = rel.account_tax_id
		                  WHERE rel.sale_order_line_id = sale_order_line.id
		                    AND t.amount_type = 'percent'
		                    AND t.active IS NOT FALSE), 0)::float8,
		        COALESCE((SELECT array_agg(rel.account_tax_id ORDER BY rel.account_tax_id)
		                  FROM sale_order_line_account_tax_rel rel
		                  WHERE rel.sale_order_line_id = sale_order_line.id), '{}')::int8[]
		 FROM `+saleOrderLineTable+`
		 WHERE order_id = $1 AND product_id IS NOT NULL
		   AND COALESCE(product_uom_qty, 0) - COALESCE(qty_invoiced, 0) > 0.00001
		 ORDER BY id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("failed to load sale order lines of order %d: %w", orderID, err)
	}
	defer rows.Close()

	var lines []saleOrderLineForInvoice
	for rows.Next() {
		var line saleOrderLineForInvoice
		if err := rows.Scan(&line.orderLineID, &line.productID, &line.quantity, &line.priceUnit, &line.description, &line.taxPercent, &line.taxIDs); err != nil {
			return nil, fmt.Errorf("failed to scan sale order line of order %d: %w", orderID, err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read sale order lines of order %d: %w", orderID, err)
	}
	return lines, nil
}

// firstAccountID returns the first id a lookup query yields, or 0 when it
// matches nothing.
func firstAccountID(ctx context.Context, pool *db.Pool, query string) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, query).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("failed to resolve an accounting record: %w", err)
	}
	return id, nil
}

func roundCurrency(value float64) float64 {
	return math.Round(value*100) / 100
}
