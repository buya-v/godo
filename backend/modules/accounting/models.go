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

	// Account model. Odoo 18 has no account.account.type model and no
	// user_type_id/internal_type fields: account_type (a stored selection)
	// replaced them, and APP-ACC-001q already gave godo that surface.
	accountFields := map[string]*registry.Field{
		"code": registry.NewField("code", "char", "Code", true, false, true, "", "", "", "", []string{}),
		"name": registry.NewField("name", "char", "Account Name", true, false, true, "", "", "", "", []string{}),
		"account_type": registry.NewField("account_type", "selection", "Account Type", false, false, true, "", "", "", "", []string{}).
			SetSelection(
				"asset_receivable", "Receivable",
				"asset_cash", "Bank and Cash",
				"asset_current", "Current Assets",
				"asset_non_current", "Non-current Assets",
				"asset_prepayments", "Prepayments",
				"asset_fixed", "Fixed Assets",
				"liability_payable", "Payable",
				"liability_credit_card", "Credit Card",
				"liability_current", "Current Liabilities",
				"liability_non_current", "Non-current Liabilities",
				"equity", "Equity",
				"equity_unaffected", "Current Year Earnings",
				"income", "Income",
				"income_other", "Other Income",
				"expense", "Expenses",
				"expense_depreciation", "Depreciation",
				"expense_direct_cost", "Cost of Revenue",
				"off_balance", "Off-Balance Sheet",
			),
		"reconcile":  registry.NewField("reconcile", "boolean", "Allow Reconciliation", false, false, true, "", "", "", "", []string{}),
		"deprecated": registry.NewField("deprecated", "boolean", "Deprecated", false, false, true, "", "", "", "", []string{}),
		// APP-ACC-001u: the pinned Odoo 18 reference replaced the scalar
		// company_id with a company_ids many2many (Odoo made accounts shareable
		// across companies in 17), stored in
		// account_account_res_company_rel(account_account_id, res_company_id).
		// The reference reports the field required; godo keeps it optional
		// because every godo many2many is optional and its create path has no
		// per-model default that would supply the current company -- a recorded
		// divergence, not a silent behaviour change.
		"company_ids": registry.NewField("company_ids", "many2many", "Organisations", false, false, true, "res.company", "", "", "", []string{}).
			SetRelationTable("account_account_res_company_rel", "account_account_id", "res_company_id"),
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
		"company_id":          registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		"country_id":          registry.NewField("country_id", "many2one", "Country", false, false, true, "res.country", "", "", "", []string{}),
	}
	taxModel := registry.NewModel("account.tax", "account_tax", "Tax", "accounting", taxFields)
	reg.Register(taxModel)

	// Journal model
	journalFields := map[string]*registry.Field{
		"name":               registry.NewField("name", "char", "Journal Name", true, false, true, "", "", "", "", []string{}),
		"code":               registry.NewField("code", "char", "Short Code", true, false, true, "", "", "", "", []string{}),
		"type": registry.NewField("type", "selection", "Type", true, false, true, "", "", "", "", []string{}).
			SetSelection("sale", "Sales", "purchase", "Purchase", "cash", "Cash", "bank", "Bank", "credit", "Credit Card", "general", "Miscellaneous"),
		"default_account_id": registry.NewField("default_account_id", "many2one", "Default Account", false, false, true, "account.account", "", "", "", []string{}),
		"company_id":         registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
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
		"move_type": registry.NewField("move_type", "selection", "Type", false, false, true, "", "", "", "", []string{}).
			SetSelection("entry", "Journal Entry", "out_invoice", "Customer Invoice", "out_refund", "Customer Credit Note", "in_invoice", "Vendor Bill", "in_refund", "Vendor Credit Note", "out_receipt", "Sales Receipt", "in_receipt", "Purchase Receipt"),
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
		"company_id":      registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		// invoice_incoterm_id and incoterm_location are the reference
		// account.move fields that carry an invoice's Incoterms selection and
		// the named place it applies to (APP-ACC-001g). account.incoterms is
		// registered by this module (000018); this only wires the two header
		// fields and does not default or propagate an incoterm.
		"invoice_incoterm_id": registry.NewField("invoice_incoterm_id", "many2one", "Incoterm", false, false, true, "account.incoterms", "", "International Commercial Terms are a series of predefined commercial terms used in international transactions.", "", []string{}),
		"incoterm_location":   registry.NewField("incoterm_location", "char", "Incoterm Location", false, false, true, "", "", "", "", []string{}),
		// delivery_date is the reference account.move Date that sale_stock
		// derives from the invoice's sale orders' effective_date (APP-ACC-001m).
		// The reference marks it stored but readonly=False, so a manual value is
		// legal; godo writes it from the order at invoice creation and again
		// when effective_date changes. The declared inverse matches the
		// reference's _inverse_delivery_date: an explicit write is authoritative
		// and survives the next recompute (APP-ACC-001r).
		"delivery_date": registry.NewField("delivery_date", "date", "Delivery Date", false, false, true, "", "", "", "", []string{}).
			SetInverse("_inverse_delivery_date"),
		// show_delivery_date is the reference's non-stored boolean that gates
		// the Delivery Date field: sale_stock's _compute_show_delivery_date
		// exposes it only for a sale document (out_invoice/out_refund), and its
		// only dependency is delivery_date. The field is declared non-stored and
		// readonly; internal/models registers the compute (APP-ACC-001r).
		"show_delivery_date": registry.NewField("show_delivery_date", "boolean", "Show Delivery Date", false, true, false, "", "", "", "_compute_show_delivery_date", []string{"delivery_date"}),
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
		// ("Discount (%)", writable); price_subtotal is the untaxed base (the
		// gross amount unless a price-included tax is backed out of it) and
		// price_total adds the line's taxes. The tax split depends on tax_ids,
		// so a change to the linked taxes recomputes both. The reference
		// stores monetary values; godo stores every money field as float.
		"discount":       registry.NewField("discount", "float", "Discount (%)", false, false, true, "", "", "", "", []string{}),
		"price_subtotal": registry.NewField("price_subtotal", "float", "Subtotal", false, true, true, "", "", "", "_compute_amount", []string{"quantity", "price_unit", "discount", "tax_ids"}),
		"price_total":    registry.NewField("price_total", "float", "Total", false, true, true, "", "", "", "_compute_amount", []string{"quantity", "price_unit", "discount", "tax_ids"}),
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
		"company_id": registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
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
		"company_id": registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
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

	// Payment method dictionary (APP-ACC-001e). The reference's
	// account.payment.method is the small set of methods the payment flow
	// selects from; it ships exactly two manual methods, one per direction,
	// held under the xmlids account.account_payment_method_manual_in and
	// account.account_payment_method_manual_out. Migration 000018 creates the
	// table and seeds those two rows with the reference's own name, code and
	// payment_type. The reference's account.payment.method.line model and the
	// account.payment.payment_method_line_id field that points at it are NOT
	// modelled here, and the payment registration flow is unchanged, so
	// resolving a method from a payment is still open.
	methodFields := map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", []string{}),
		"code": registry.NewField("code", "char", "Code", true, false, true, "", "", "", "", []string{}),
		"payment_type": registry.NewField("payment_type", "selection", "Payment Type", true, false, true, "", "", "", "", []string{}).
			SetSelection(
				"inbound", "Inbound",
				"outbound", "Outbound",
			),
	}
	reg.Register(registry.NewModel("account.payment.method", "account_payment_method", "Payment Method", "accounting", methodFields))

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
		"company_id":             registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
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
		"company_id":    registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
	}
	reg.Register(registry.NewTransientModel("account.payment.register", "account_payment_register", "Pay", registerFields))

	// Bank statement model (APP-ACC-001c, first slice). The reference's
	// account.bank.statement is the header a reconciliation is performed
	// against: a reference (name), a date, the starting and ending book
	// balances and the journal whose lines it groups. godo had neither this
	// model nor account.bank.statement.line, which is why the capability row
	// could not be verified. This slice registers the model surface only;
	// reconciliation, matching and any effect on account.move.payment_state
	// remain unimplemented and are recorded as still open.
	//
	// The reference types balance_start / balance_end_real as monetary; godo
	// stores every money field (account.move.amount_total, account.payment.
	// amount, ...) as float, so these are float too. That mapping is a recorded
	// divergence, not a claim of parity. The reference also carries company_id,
	// currency_id and, on the line, the account.move fields it inherits
	// (move_id, journal_id, date, company_id); none of those are modelled here.
	statementFields := map[string]*registry.Field{
		"name":             registry.NewField("name", "char", "Reference", false, false, true, "", "", "", "", []string{}),
		"date":             registry.NewField("date", "date", "Date", false, false, true, "", "", "", "", []string{}),
		"balance_start":    registry.NewField("balance_start", "float", "Starting Balance", false, false, true, "", "", "", "", []string{}),
		"balance_end_real": registry.NewField("balance_end_real", "float", "Ending Balance", false, false, true, "", "", "", "", []string{}),
		"journal_id":       registry.NewField("journal_id", "many2one", "Journal", false, false, true, "account.journal", "", "", "", []string{}),
		"line_ids":         registry.NewField("line_ids", "one2many", "Statement lines", false, false, false, "account.bank.statement.line", "", "", "", []string{}).SetRelationField("statement_id"),
	}
	reg.Register(registry.NewModel("account.bank.statement", "account_bank_statement", "Bank Statement", "accounting", statementFields))

	// The statement's lines. The reference's line is an account.move delegate
	// with the four statement-specific stored fields modelled here: the amount,
	// the partner, the bank statement label (payment_ref) and the statement it
	// belongs to. The rest of the reference's line fields are inherited from
	// account.move and are not part of this slice.
	statementLineFields := map[string]*registry.Field{
		"statement_id": registry.NewField("statement_id", "many2one", "Statement", false, false, true, "account.bank.statement", "", "", "", []string{}),
		"amount":       registry.NewField("amount", "float", "Amount", false, false, true, "", "", "", "", []string{}),
		"partner_id":   registry.NewField("partner_id", "many2one", "Partner", false, false, true, "res.partner", "", "", "", []string{}),
		"payment_ref":  registry.NewField("payment_ref", "char", "Label", false, false, true, "", "", "", "", []string{}),
	}
	reg.Register(registry.NewModel("account.bank.statement.line", "account_bank_statement_line", "Bank Statement Line", "accounting", statementLineFields))

	// account.payment.term / account.payment.term.line (APP-ACC-001d, first
	// slice). The pinned reference's account.payment.term is the schedule that
	// turns an invoice into due dates: a named term holding one or more lines.
	// The stored surface measured on godo_ref_apps and modelled here is the
	// name ("Payment Terms"), the invoice description (note, html
	// "Description on the Invoice"), the owning company and the one2many of
	// its lines. On the line: the share of the total (value, selection
	// percent/fixed, "Value"), the share amount (value_amount, float "Due"),
	// how the due date is computed (delay_type, "Delay Type" plus the
	// nb_days "Days" and days_next_month "Days on the next month" the
	// reference combines) and the term it belongs to. godo stores the note as
	// html like the reference; the reference's other term fields (active,
	// sequence, the early-payment-discount group, the example preview) and the
	// line's computed display_days_next_month are not modelled. Wiring a term
	// into an invoice's due-date computation is deliberately NOT done here and
	// remains open.
	paymentTermFields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Payment Terms", true, false, true, "", "", "", "", []string{}),
		"note":       registry.NewField("note", "html", "Description on the Invoice", false, false, true, "", "", "", "", []string{}),
		"company_id": registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		"line_ids":   registry.NewField("line_ids", "one2many", "Terms", false, false, false, "account.payment.term.line", "", "", "", []string{}).SetRelationField("payment_id"),
	}
	reg.Register(registry.NewModel("account.payment.term", "account_payment_term", "Payment Terms", "accounting", paymentTermFields))

	// The term's lines. value is the reference's percent/fixed selector and
	// delay_type its due-date shape; the two integer/char day fields carry the
	// number the selected delay type applies. The relation payment_id is the
	// inverse account.payment.term.line_ids reads through and the reference's
	// foreign key, cascade-deleted with its term.
	paymentTermLineFields := map[string]*registry.Field{
		"payment_id": registry.NewField("payment_id", "many2one", "Payment Terms", true, false, true, "account.payment.term", "", "", "", []string{}),
		"value": registry.NewField("value", "selection", "Value", true, false, true, "", "", "", "", []string{}).
			SetSelection(
				"percent", "Percent",
				"fixed", "Fixed",
			),
		"value_amount": registry.NewField("value_amount", "float", "Due", false, false, true, "", "", "", "", []string{}),
		"delay_type": registry.NewField("delay_type", "selection", "Delay Type", true, false, true, "", "", "", "", []string{}).
			SetSelection(
				"days_after", "Days after invoice date",
				"days_after_end_of_month", "Days after end of month",
				"days_after_end_of_next_month", "Days after end of next month",
				"days_end_of_month_on_the", "Days end of month on the",
			),
		"nb_days":         registry.NewField("nb_days", "integer", "Days", false, false, true, "", "", "", "", []string{}),
		"days_next_month": registry.NewField("days_next_month", "char", "Days on the next month", false, false, true, "", "", "", "", []string{}),
	}
	reg.Register(registry.NewModel("account.payment.term.line", "account_payment_term_line", "Payment Terms Line", "accounting", paymentTermLineFields))

	// account.incoterms (APP-ACC-001f, first slice). The pinned reference's
	// account.incoterms is the data-bearing Incoterms reference table (11
	// rows) that godo did not register. The stored surface measured on
	// godo_ref_apps and modelled here is the name ("Name", required and
	// translated), the standard three-letter code ("Code", required) and
	// active ("Active"). Migration 000018 seeds the reference's 11 rows under
	// its own xmlids (account.incoterm_<CODE>). Wiring the model into
	// invoicing or delivery -- the reference's account.move.invoice_incoterm_id
	// / incoterm_location and sale.order.incoterm / incoterm_location -- is
	// deliberately NOT done here and remains open.
	incotermFields := map[string]*registry.Field{
		"name":   registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", []string{}).SetTranslate(true),
		"code":   registry.NewField("code", "char", "Code", true, false, true, "", "", "", "", []string{}),
		"active": registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
	}
	reg.Register(registry.NewModel("account.incoterms", "account_incoterms", "Incoterms", "accounting", incotermFields))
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

// accountRound2 rounds a money value to the reference's two-decimal currency
// precision using the reference's HALF-UP method. The reference's float_round
// adds a magnitude-scaled epsilon before rounding so a decimal tie whose binary
// representation falls just below the tie (4.725 is stored as
// 4.7249999999999996) still rounds away from zero; godo does the same, which is
// what makes 4.725 read 4.73 rather than 4.72.
func accountRound2(value float64) float64 {
	if value == 0 {
		return 0
	}
	normalized := value * 100
	epsilon := math.Pow(2, math.Log2(math.Abs(normalized))-50)
	return math.Round(normalized+math.Copysign(epsilon, normalized)) / 100
}

// accountMoveLineAmount is the line's gross amount before the tax split:
// quantity * price_unit * (1 - discount/100), rounded to the reference's
// currency precision of two decimals. Without a price-included tax it is the
// line's price_subtotal; accountLineBaseAndTax backs an included tax out of it
// to produce price_subtotal, and computeAccountMoveLineTotal adds the tax back
// to produce price_total.
func accountMoveLineAmount(record map[string]interface{}) float64 {
	quantity := accountRecordFloat(record, "quantity")
	priceUnit := accountRecordFloat(record, "price_unit")
	discount := accountRecordFloat(record, "discount")
	return accountRound2(quantity * priceUnit * (1 - discount/100))
}

func computeAccountMoveLineSubtotal(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	gross := accountMoveLineAmount(record)
	if recordID <= 0 {
		return gross, nil
	}
	taxes, err := accountMoveLineTaxes(ctx, recordID)
	if err != nil {
		return nil, err
	}
	base, _ := accountLineBaseAndTax(record, gross, taxes)
	return base, nil
}

func computeAccountMoveLineTotal(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	gross := accountMoveLineAmount(record)
	if recordID <= 0 {
		return gross, nil
	}
	taxes, err := accountMoveLineTaxes(ctx, recordID)
	if err != nil {
		return nil, err
	}
	base, tax := accountLineBaseAndTax(record, gross, taxes)
	return accountRound2(base + tax), nil
}

// accountMoveLineTax is the subset of account.tax a line's total needs: the
// computation kind, its rate or flat amount, and whether the linked price
// already includes it.
type accountMoveLineTax struct {
	amount       float64
	amountType   string
	priceInclude bool
}

// accountMoveLineTaxes reads the taxes linked to the line through
// account_move_line_account_tax_rel in the reference's sequence order, so
// several taxes are summed in the order the reference lists them.
func accountMoveLineTaxes(ctx context.Context, lineID int64) ([]accountMoveLineTax, error) {
	pool, err := accountPool(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT t.amount, COALESCE(t.amount_type, ''), COALESCE(t.price_include, FALSE)
		FROM account_move_line_account_tax_rel rel
		JOIN account_tax t ON t.id = rel.account_tax_id
		WHERE rel.account_move_line_id = $1
		  AND t.active IS NOT FALSE
		ORDER BY t.sequence, t.id
	`, lineID)
	if err != nil {
		return nil, fmt.Errorf("failed to read line taxes: %w", err)
	}
	defer rows.Close()
	var taxes []accountMoveLineTax
	for rows.Next() {
		var amount pgtype.Numeric
		var amountType string
		var priceInclude bool
		if err := rows.Scan(&amount, &amountType, &priceInclude); err != nil {
			return nil, fmt.Errorf("failed to scan line tax: %w", err)
		}
		value, err := amount.Float64Value()
		if err != nil || !value.Valid {
			continue
		}
		taxes = append(taxes, accountMoveLineTax{
			amount:       value.Float64,
			amountType:   amountType,
			priceInclude: priceInclude,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read line taxes: %w", err)
	}
	return taxes, nil
}

// accountLineBaseAndTax splits the line's gross amount into the untaxed base
// and the total tax, matching the reference for the shapes measured on
// godo_ref_apps:
//
//   - a percent tax with price_include backs the tax out of the gross amount:
//     the base is gross / (1 + rate/100), and the tax is the rate applied to
//     that base;
//   - a percent tax without it applies to the base;
//   - a fixed tax is amount * quantity.
//
// Each tax is rounded to the currency's two decimals before the amounts are
// summed, so two percent taxes read their individually rounded amounts added
// together (4.73 + 1.58 = 6.31), not one rate applied once to the base.
// group/division taxes and include_base_amount are not modelled here.
func accountLineBaseAndTax(record map[string]interface{}, gross float64, taxes []accountMoveLineTax) (float64, float64) {
	includedRate := 0.0
	for _, tax := range taxes {
		if tax.amountType == "percent" && tax.priceInclude {
			includedRate += tax.amount
		}
	}
	base := gross
	if includedRate != 0 {
		base = accountRound2(gross / (1 + includedRate/100))
	}
	total := 0.0
	for _, tax := range taxes {
		switch tax.amountType {
		case "percent":
			total += accountRound2(base * tax.amount / 100)
		case "fixed":
			total += accountRound2(tax.amount * accountRecordFloat(record, "quantity"))
		}
	}
	return base, accountRound2(total)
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
