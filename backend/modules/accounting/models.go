package accounting

import (
	"context"
	"fmt"
	"math"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	reg := registry.GetRegistry()

	// Account Type model
	accountTypeFields := map[string]*registry.Field{
		"name":                    registry.NewField("name", "char", "Type Name", true, false, true, "", "", "", "", []string{}),
		"type":                    registry.NewField("type", "selection", "Type", true, false, true, "", "", "", "", []string{}),
		"include_initial_balance": registry.NewField("include_initial_balance", "boolean", "Bring Accounts Balance Forward", false, false, true, "", "", "", "", []string{}),
	}
	accountTypeModel := registry.NewModel("account.account.type", "account_account_type", "Account Type", "accounting", accountTypeFields)
	reg.Register(accountTypeModel)

	// Account model
	accountFields := map[string]*registry.Field{
		"code":          registry.NewField("code", "char", "Code", true, false, true, "", "", "", "", []string{}),
		"name":          registry.NewField("name", "char", "Account Name", true, false, true, "", "", "", "", []string{}),
		"user_type_id":  registry.NewField("user_type_id", "many2one", "Type", false, false, true, "account.account.type", "", "", "", []string{}),
		"internal_type": registry.NewField("internal_type", "selection", "Internal Type", false, false, true, "", "", "", "", []string{}),
		"reconcile":     registry.NewField("reconcile", "boolean", "Allow Reconciliation", false, false, true, "", "", "", "", []string{}),
		"deprecated":    registry.NewField("deprecated", "boolean", "Deprecated", false, false, true, "", "", "", "", []string{}),
		"company_id":    registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
	}
	accountModel := registry.NewModel("account.account", "account_account", "Account", "accounting", accountFields)
	reg.Register(accountModel)

	// Tax model (ACC-TAX-001). The reference's account.tax is a named rate with
	// a computation kind, the journal side it applies to and the flags that
	// change how it is applied. godo stores the fields it can serve; the
	// selection options are the reference's own values (read from
	// godo_ref_apps fields_get). tax_group_id and the repartition-line checks
	// are not modelled, and price_include is stored directly rather than
	// computed from the repartition lines the reference derives it from.
	taxFields := map[string]*registry.Field{
		"name":     registry.NewField("name", "char", "Tax Name", true, false, true, "", "", "", "", []string{}),
		"amount":   registry.NewField("amount", "float", "Amount", true, false, true, "", "", "", "", []string{}),
		"sequence": registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", []string{}),
		"amount_type": registry.NewField("amount_type", "selection", "Tax Computation", true, false, true, "", "", "", "", []string{}).
			SetSelection(
				"group", "Group of Taxes",
				"fixed", "Fixed",
				"percent", "Percentage",
				"division", "Percentage Tax Included",
			),
		"type_tax_use": registry.NewField("type_tax_use", "selection", "Tax Type", true, false, true, "", "", "", "", []string{}).
			SetSelection(
				"sale", "Sales",
				"purchase", "Purchases",
				"none", "None",
			),
		"tax_scope": registry.NewField("tax_scope", "selection", "Tax Scope", false, false, true, "", "", "", "", []string{}).
			SetSelection(
				"service", "Services",
				"consu", "Goods",
			),
		"tax_exigibility": registry.NewField("tax_exigibility", "selection", "Tax Exigibility", false, false, true, "", "", "", "", []string{}).
			SetSelection(
				"on_invoice", "Based on Invoice",
				"on_payment", "Based on Payment",
			),
		"price_include_override": registry.NewField("price_include_override", "selection", "Included in Price", false, false, true, "", "", "", "", []string{}).
			SetSelection(
				"tax_included", "Tax Included",
				"tax_excluded", "Tax Excluded",
			),
		"price_include":       registry.NewField("price_include", "boolean", "Included in Price", false, false, true, "", "", "", "", []string{}),
		"include_base_amount": registry.NewField("include_base_amount", "boolean", "Affect Base of Subsequent Taxes", false, false, true, "", "", "", "", []string{}),
		"is_base_affected":    registry.NewField("is_base_affected", "boolean", "Base Affected by Previous Taxes", false, false, true, "", "", "", "", []string{}),
		"active":              registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
		"company_id":          registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
		"country_id":          registry.NewField("country_id", "many2one", "Country", false, false, true, "res.country", "", "", "", []string{}),
	}
	taxModel := registry.NewModel("account.tax", "account_tax", "Tax", "accounting", taxFields)
	reg.Register(taxModel)

	// Journal model
	journalFields := map[string]*registry.Field{
		"name":               registry.NewField("name", "char", "Journal Name", true, false, true, "", "", "", "", []string{}),
		"code":               registry.NewField("code", "char", "Short Code", true, false, true, "", "", "", "", []string{}),
		"type":               registry.NewField("type", "selection", "Type", true, false, true, "", "", "", "", []string{}),
		"default_account_id": registry.NewField("default_account_id", "many2one", "Default Account", false, false, true, "account.account", "", "", "", []string{}),
		"company_id":         registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
		"active":             registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
	}
	journalModel := registry.NewModel("account.journal", "account_journal", "Journal", "accounting", journalFields)
	reg.Register(journalModel)

	// Journal Entry model
	moveFields := map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Number", true, false, true, "", "", "", "", []string{}),
		"date": registry.NewField("date", "date", "Date", true, false, true, "", "", "", "", []string{}),
		"ref":  registry.NewField("ref", "char", "Reference", false, false, true, "", "", "", "", []string{}),
		"state": registry.NewField("state", "selection", "Status", false, false, true, "", "", "", "", []string{}).
			SetSelection("draft", "Draft", "posted", "Posted", "cancel", "Cancelled"),
		"move_type":    registry.NewField("move_type", "selection", "Type", false, false, true, "", "", "", "", []string{}),
		"journal_id":   registry.NewField("journal_id", "many2one", "Journal", true, false, true, "account.journal", "", "", "", []string{}),
		"partner_id":   registry.NewField("partner_id", "many2one", "Partner", false, false, true, "res.partner", "", "", "", []string{}),
		"amount_total": registry.NewField("amount_total", "float", "Total", false, true, true, "", "", "", "_compute_amounts", []string{}),
		// invoice_origin, amount_untaxed and amount_tax are the reference
		// account.move fields sale.order's invoice step writes: the originating
		// document's reference and the untaxed/tax split of the invoice total.
		"invoice_origin": registry.NewField("invoice_origin", "char", "Origin", false, false, true, "", "", "", "", []string{}),
		"amount_untaxed": registry.NewField("amount_untaxed", "float", "Untaxed Amount", false, true, true, "", "", "", "_compute_amounts", []string{}),
		"amount_tax":     registry.NewField("amount_tax", "float", "Tax", false, true, true, "", "", "", "_compute_amounts", []string{}),
		// invoice_date, payment_state and amount_residual are the reference
		// account.move fields its action_post fills in or exposes: the invoice
		// date (today when the draft left it empty), the payment state and the
		// still-unpaid amount. godo's foundation did not model them, so the
		// posting flow in internal/models/account_move_methods.go writes them.
		"invoice_date": registry.NewField("invoice_date", "date", "Invoice Date", false, false, true, "", "", "", "", []string{}),
		"payment_state": registry.NewField("payment_state", "selection", "Payment Status", false, true, true, "", "", "", "", []string{}).
			SetSelection(
				"not_paid", "Not Paid",
				"in_payment", "In Payment",
				"partial", "Partially Paid",
				"paid", "Paid",
			),
		"amount_residual": registry.NewField("amount_residual", "float", "Amount Due", false, true, true, "", "", "", "", []string{}),
		"company_id":      registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
		// line_ids is the reference account.move one2many to its journal items.
		// The accounting form's Journal Items page has always shown it; the
		// field itself was never registered, so the served view named a dangling
		// field. Registering the inverse of account.move.line.move_id makes the
		// view valid.
		"line_ids": registry.NewField("line_ids", "one2many", "Journal Items", false, false, false, "account.move.line", "", "", "", []string{}).SetRelationField("move_id"),
	}
	moveModel := registry.NewModel("account.move", "account_move", "Journal Entry", "accounting", moveFields)
	reg.Register(moveModel)

	// Journal Entry Line model
	lineFields := map[string]*registry.Field{
		"move_id":    registry.NewField("move_id", "many2one", "Journal Entry", true, false, true, "account.move", "", "", "", []string{}),
		"account_id": registry.NewField("account_id", "many2one", "Account", true, false, true, "account.account", "", "", "", []string{}),
		"partner_id": registry.NewField("partner_id", "many2one", "Partner", false, false, true, "res.partner", "", "", "", []string{}),
		"name":       registry.NewField("name", "char", "Label", false, false, true, "", "", "", "", []string{}),
		"debit":      registry.NewField("debit", "float", "Debit", false, false, true, "", "", "", "", []string{}),
		"credit":     registry.NewField("credit", "float", "Credit", false, false, true, "", "", "", "", []string{}),
		"balance":    registry.NewField("balance", "float", "Balance", false, true, true, "", "", "", "", []string{}),
		"date":       registry.NewField("date", "date", "Date", false, false, true, "", "", "", "", []string{}),
		// product_id, quantity, price_unit and display_type are the reference
		// invoice-line fields: the product, the invoiced quantity and its unit
		// price, and the line kind (product vs section/note/payment term) that
		// lets a reader pick the product lines out of a move.
		"product_id": registry.NewField("product_id", "many2one", "Product", false, false, true, "product.product", "", "", "", []string{}),
		"quantity":   registry.NewField("quantity", "float", "Quantity", false, false, true, "", "", "", "", []string{}),
		"price_unit": registry.NewField("price_unit", "float", "Unit Price", false, false, true, "", "", "", "", []string{}),
		// discount, price_subtotal and price_total are the reference's
		// account.move.line amount fields. discount is the line's percentage
		// ("Discount (%)", writable); price_subtotal is the discounted,
		// untaxed amount and price_total adds the line's percent taxes. The
		// reference stores monetary values; godo stores every money field as
		// float.
		"discount":       registry.NewField("discount", "float", "Discount (%)", false, false, true, "", "", "", "", []string{}),
		"price_subtotal": registry.NewField("price_subtotal", "float", "Subtotal", false, true, true, "", "", "", "_compute_amount", []string{"quantity", "price_unit", "discount"}),
		"price_total":    registry.NewField("price_total", "float", "Total", false, true, true, "", "", "", "_compute_amount", []string{"quantity", "price_unit", "discount"}),
		// tax_ids is the reference's many2many link from a journal item to the
		// account.tax rows applied to it (relation account_move_line_tax_rel).
		// The reference computes price_total from it; godo reads the same
		// junction when recomputing the line.
		"tax_ids": registry.NewField("tax_ids", "many2many", "Taxes", false, false, true, "account.tax", "", "", "", []string{}).
			SetRelationTable("account_move_line_account_tax_rel", "account_move_line_id", "account_tax_id"),
		"display_type": registry.NewField("display_type", "selection", "Display Type", false, false, true, "", "", "", "", []string{}).
			SetSelection(
				"product", "Product",
				"line_section", "Section",
				"line_note", "Note",
				"payment_term", "Payment Term",
				"tax", "Tax",
				"rounding", "Rounding",
			),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
		// sale_line_ids is the reference's many2many link from an invoice line
		// to the sale.order.line(s) it invoices (relation
		// sale_order_line_invoice_rel, invoice line first, order line second).
		// sale.advance.payment.inv writes it when it creates the draft invoice,
		// and sale.order.line.invoice_lines is its inverse. The reference
		// declares it readonly; godo's operations.Write drops readonly keys, so
		// the sale invoice flow is the only writer of the junction.
		"sale_line_ids": registry.NewField("sale_line_ids", "many2many", "Sales Order Lines", false, true, true, "sale.order.line", "", "", "", []string{}).
			SetRelationTable("sale_order_line_invoice_rel", "invoice_line_id", "order_line_id"),
	}
	lineModel := registry.NewModel("account.move.line", "account_move_line", "Journal Item", "accounting", lineFields)
	reg.Register(lineModel)

	// The move line's subtotal fields and the move's amount fields are stored
	// computes, like their sale.order/sale.order.line counterparts: a line
	// create or a write of quantity/price_unit/discount recomputes the line's
	// price_subtotal/price_total, and the write path then recomputes the
	// stored computed fields of the parent account.move through move_id.
	computeRegistry := computed.GetMethodRegistry()
	computeRegistry.Register("account.move.line", "price_subtotal", computeAccountMoveLineSubtotal)
	computeRegistry.Register("account.move.line", "price_total", computeAccountMoveLineTotal)
	computeRegistry.Register("account.move", "amount_untaxed", computeAccountMoveAmountUntaxed)
	computeRegistry.Register("account.move", "amount_tax", computeAccountMoveAmountTax)
	computeRegistry.Register("account.move", "amount_total", computeAccountMoveAmountTotal)

	// Payment model (APP-ACC-001). The reference's account.payment records a
	// payment on a bank/cash journal; action_post creates and posts the
	// balanced account.move it carries in move_id. godo models the fields the
	// slice needs to build and carry that entry: the journal, the company and
	// partner, the direction (payment_type) and counterpart kind (partner_type),
	// the amount, the outstanding and destination accounts the two move lines
	// hit, the date, the state and the journal entry. The reference also carries
	// payment_method_line_id and memo; godo has no account.payment.method.line
	// model, so those are recorded as divergences rather than invented.
	paymentFields := map[string]*registry.Field{
		"move_id":    registry.NewField("move_id", "many2one", "Journal Entry", false, true, true, "account.move", "", "", "", []string{}),
		"journal_id": registry.NewField("journal_id", "many2one", "Journal", true, false, true, "account.journal", "", "", "", []string{}),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
		"partner_id": registry.NewField("partner_id", "many2one", "Partner", false, false, true, "res.partner", "", "", "", []string{}),
		"partner_type": registry.NewField("partner_type", "selection", "Partner Type", true, false, true, "", "", "", "", []string{}).
			SetSelection(
				"customer", "Customer",
				"supplier", "Vendor",
			),
		"payment_type": registry.NewField("payment_type", "selection", "Payment Type", true, false, true, "", "", "", "", []string{}).
			SetSelection(
				"inbound", "Receive Money",
				"outbound", "Send Money",
			),
		"amount":                 registry.NewField("amount", "float", "Amount", true, false, true, "", "", "", "", []string{}),
		"outstanding_account_id": registry.NewField("outstanding_account_id", "many2one", "Outstanding Account", false, true, true, "account.account", "", "", "", []string{}),
		"destination_account_id": registry.NewField("destination_account_id", "many2one", "Destination Account", false, true, true, "account.account", "", "", "", []string{}),
		"date":                   registry.NewField("date", "date", "Payment Date", true, false, true, "", "", "", "", []string{}),
		"state": registry.NewField("state", "selection", "Status", false, true, true, "", "", "", "", []string{}).
			SetSelection(
				"draft", "Draft",
				"in_process", "In Process",
				"paid", "Paid",
				"canceled", "Canceled",
				"rejected", "Rejected",
			),
	}
	paymentModel := registry.NewModel("account.payment", "account_payment", "Payment", "accounting", paymentFields)
	reg.Register(paymentModel)

	// Partial reconcile model (APP-ACC-001 slice 2). The reference links one
	// debit and one credit line on the same reconcileable account; the invoice's
	// amount_residual and payment_state are computed from these rows. Only the
	// fields the register-payment flow and its computation need are modelled.
	partialFields := map[string]*registry.Field{
		"debit_move_id":          registry.NewField("debit_move_id", "many2one", "Debit Move", true, false, true, "account.move.line", "", "", "", []string{}),
		"credit_move_id":         registry.NewField("credit_move_id", "many2one", "Credit Move", true, false, true, "account.move.line", "", "", "", []string{}),
		"amount":                 registry.NewField("amount", "float", "Amount", true, false, true, "", "", "", "", []string{}),
		"debit_amount_currency":  registry.NewField("debit_amount_currency", "float", "Debit Amount Currency", false, false, true, "", "", "", "", []string{}),
		"credit_amount_currency": registry.NewField("credit_amount_currency", "float", "Credit Amount Currency", false, false, true, "", "", "", "", []string{}),
		"company_id":             registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
	}
	reg.Register(registry.NewModel("account.partial.reconcile", "account_partial_reconcile", "Partial Reconcile", "accounting", partialFields))

	// account.payment.register wizard. The web client opens it from an invoice
	// with context active_model=account.move, active_ids=[invoice]; the caller
	// sets payment_date, journal_id and amount, and action_create_payments reads
	// the invoice from that context to build and post the payment, reconcile it
	// and return the payment's action. The reference's partner/communication/
	// payment_type are onchange-computed, so they are not stored here.
	registerFields := map[string]*registry.Field{
		"payment_date": registry.NewField("payment_date", "date", "Payment Date", true, false, true, "", "", "", "", []string{}),
		"journal_id":   registry.NewField("journal_id", "many2one", "Journal", true, false, true, "account.journal", "", "", "", []string{}),
		"amount":       registry.NewField("amount", "float", "Amount", true, false, true, "", "", "", "", []string{}),
		"payment_type": registry.NewField("payment_type", "selection", "Payment Type", false, false, true, "", "", "", "", []string{}).
			SetSelection("inbound", "Receive Money", "outbound", "Send Money"),
		"partner_type": registry.NewField("partner_type", "selection", "Partner Type", false, false, true, "", "", "", "", []string{}).
			SetSelection("customer", "Customer", "supplier", "Vendor"),
		"partner_id":    registry.NewField("partner_id", "many2one", "Partner", false, false, true, "res.partner", "", "", "", []string{}),
		"communication": registry.NewField("communication", "char", "Memo", false, false, true, "", "", "", "", []string{}),
		"company_id":    registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
	}
	reg.Register(registry.NewTransientModel("account.payment.register", "account_payment_register", "Pay", registerFields))
}

// accountRecordFloat reads a numeric field from a compute's record map. A
// missing or null value reads as zero, the value the reference gives an unset
// monetary field.
func accountRecordFloat(record map[string]interface{}, name string) float64 {
	value, ok := record[name]
	if !ok || value == nil {
		return 0
	}
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int64:
		return float64(v)
	case int:
		return float64(v)
	case pgtype.Numeric:
		f, err := v.Float64Value()
		if err != nil || !f.Valid {
			return 0
		}
		return f.Float64
	default:
		return 0
	}
}

func accountRound2(value float64) float64 {
	return math.Round(value*100) / 100
}

// accountMoveLineAmount is the line's discounted, untaxed amount:
// quantity * price_unit * (1 - discount/100), rounded to the reference's
// currency precision of two decimals. It is the line's price_subtotal; the
// percent taxes linked through tax_ids are added by computeAccountMoveLineTotal
// to produce price_total.
func accountMoveLineAmount(record map[string]interface{}) float64 {
	quantity := accountRecordFloat(record, "quantity")
	priceUnit := accountRecordFloat(record, "price_unit")
	discount := accountRecordFloat(record, "discount")
	return accountRound2(quantity * priceUnit * (1 - discount/100))
}

func computeAccountMoveLineSubtotal(_ context.Context, _ int64, record map[string]interface{}) (interface{}, error) {
	return accountMoveLineAmount(record), nil
}

func computeAccountMoveLineTotal(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	subtotal := accountMoveLineAmount(record)
	if recordID <= 0 {
		return subtotal, nil
	}
	percent, err := accountMoveLineTaxPercent(ctx, recordID)
	if err != nil {
		return nil, err
	}
	if percent == 0 {
		return subtotal, nil
	}
	return accountRound2(subtotal + subtotal*percent/100), nil
}

// accountMoveLineTaxPercent sums the rates of the percent taxes linked to the
// line through account_move_line_account_tax_rel. A line with no taxes, or only
// fixed/group taxes, returns 0; only amount_type = "percent" changes
// price_total, which is what this slice implements. The reference applies a
// fixed tax as a flat amount per unit and a group tax as the sum of its
// children; neither is modelled here (recorded on TECH-004 rather than
// guessed).
func accountMoveLineTaxPercent(ctx context.Context, lineID int64) (float64, error) {
	pool, err := accountPool(ctx)
	if err != nil {
		return 0, err
	}
	var percent pgtype.Numeric
	err = pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(t.amount), 0)
		FROM account_move_line_account_tax_rel rel
		JOIN account_tax t ON t.id = rel.account_tax_id
		WHERE rel.account_move_line_id = $1
		  AND t.amount_type = 'percent'
		  AND t.active IS NOT FALSE
	`, lineID).Scan(&percent)
	if err != nil {
		return 0, fmt.Errorf("failed to read line taxes: %w", err)
	}
	value, err := percent.Float64Value()
	if err != nil || !value.Valid {
		return 0, nil
	}
	return value.Float64, nil
}

// accountIsInvoiceMoveType reports whether the move carries invoice amounts.
// account.move's amount_untaxed/amount_tax/amount_total are the invoice's own
// figures; the other move types keep whatever their callers set, because godo
// models only the invoice leg of the reference's amount computation.
func accountIsInvoiceMoveType(moveType string) bool {
	switch moveType {
	case "out_invoice", "in_invoice", "out_refund", "in_refund":
		return true
	}
	return false
}

func accountMoveType(record map[string]interface{}) string {
	if value, ok := record["move_type"].(string); ok {
		return value
	}
	return ""
}

// accountPool resolves the database pool from the recompute context's
// environment, as sale.order's line-total computes do.
func accountPool(ctx context.Context) (*db.Pool, error) {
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

// accountMoveLineSum sums a stored line column over the move's lines. The
// reference derives the invoice amounts from its line_ids; reading the same
// rows through SQL is the equivalent when the recompute runs.
func accountMoveLineSum(ctx context.Context, moveID int64, column string) (float64, error) {
	pool, err := accountPool(ctx)
	if err != nil {
		return 0, err
	}
	var total pgtype.Numeric
	err = pool.QueryRow(ctx, fmt.Sprintf(
		"SELECT COALESCE(SUM(%s), 0) FROM account_move_line WHERE move_id = $1", column), moveID).Scan(&total)
	if err != nil {
		return 0, err
	}
	value, err := total.Float64Value()
	if err != nil || !value.Valid {
		return 0, nil
	}
	return accountRound2(value.Float64), nil
}

func computeAccountMoveAmountUntaxed(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	if !accountIsInvoiceMoveType(accountMoveType(record)) {
		return record["amount_untaxed"], nil
	}
	total, err := accountMoveLineSum(ctx, recordID, "price_subtotal")
	if err != nil {
		return nil, err
	}
	return total, nil
}

func computeAccountMoveAmountTax(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	if !accountIsInvoiceMoveType(accountMoveType(record)) {
		return record["amount_tax"], nil
	}
	total, err := accountMoveLineSum(ctx, recordID, "price_total")
	if err != nil {
		return nil, err
	}
	untaxed, err := accountMoveLineSum(ctx, recordID, "price_subtotal")
	if err != nil {
		return nil, err
	}
	return accountRound2(total - untaxed), nil
}

func computeAccountMoveAmountTotal(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	if !accountIsInvoiceMoveType(accountMoveType(record)) {
		return record["amount_total"], nil
	}
	total, err := accountMoveLineSum(ctx, recordID, "price_total")
	if err != nil {
		return nil, err
	}
	return total, nil
}
