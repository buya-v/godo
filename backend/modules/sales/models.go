package sales

import (
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	reg := registry.GetRegistry()

	// Sale Order model
	// NewField params: name, typ, description, required, readonly, store, relation, index, help, compute, depends
	orderFields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Order Reference", true, false, true, "", "", "", "", []string{}),
		"partner_id": registry.NewField("partner_id", "many2one", "Customer", true, false, true, "res.partner", "", "", "", []string{}),
		// sale.order.origin comes from core sale and records the document a
		// quotation was generated from. sale_crm's action_new_quotation passes
		// the opportunity's name as default_origin.
		"origin": registry.NewField("origin", "char", "Source Document", false, false, true, "", "", "Reference of the document that generated this sales order request", "", []string{}),
		// sale_crm adds opportunity_id (many2one crm.lead) to sale.order. It is
		// declared here rather than in the crm module, which does not depend on
		// sales; the column and its guarded crm_lead foreign key are added by
		// migration 000003.
		"opportunity_id": registry.NewField("opportunity_id", "many2one", "Opportunity", false, false, true, "crm.lead", "", "", "", []string{}),
		"date_order":     registry.NewField("date_order", "datetime", "Order Date", false, false, true, "", "", "", "", []string{}),
		"state": registry.NewField("state", "selection", "Status", false, false, true, "", "", "", "", []string{}).
			SetSelection("draft", "Quotation", "sent", "Quotation Sent", "sale", "Sales Order", "cancel", "Cancelled"),
		// Core sale's stored lock flag (copy=False, as the reference declares
		// it). action_lock/action_unlock write it
		// and action_cancel refuses to cancel a locked order. The reference
		// also tracks changes (tracking=True) through its mail subsystem,
		// which godo does not have; the field itself is what the guard and
		// the cancel differential check.
		"locked":         registry.NewField("locked", "boolean", "Locked", false, false, true, "", "", "Locked orders cannot be modified.", "", []string{}).SetCopy(false),
		"amount_untaxed": registry.NewField("amount_untaxed", "float", "Untaxed Amount", false, true, true, "", "", "", "_compute_amounts", []string{}),
		"amount_tax":     registry.NewField("amount_tax", "float", "Taxes", false, true, true, "", "", "", "_compute_amounts", []string{}),
		"amount_total":   registry.NewField("amount_total", "float", "Total", false, true, true, "", "", "", "_compute_amounts", []string{}),
		"user_id":        registry.NewField("user_id", "many2one", "Salesperson", false, false, true, "res.users", "", "", "", []string{}),
		"note":           registry.NewField("note", "text", "Terms and Conditions", false, false, true, "", "", "", "", []string{}),
		// company_id and validity_date are declared in the form/list arch
		// (data/views.xml) and the table already has the columns. Without a
		// registry entry the view parser cannot resolve either field's type,
		// so they were rendered as untyped placeholders in the UI.
		"company_id": registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		// The reference computes and stores validity_date from the company's
		// quotation_validity_days, but leaves it writable (readonly=False) so
		// a user can override the computed expiration. The compute falls back
		// to NULL when the company has no positive validity configured.
		"validity_date": registry.NewField("validity_date", "date", "Expiration", false, false, true, "", "", "", "_compute_validity_date", []string{"company_id"}),
		// An order had no way to reach its own lines: the field was simply
		// absent. The reference calls it order_line, not line_ids. Its inverse
		// is sale_order_line.order_id, which no name-based guess produces, so
		// the inverse is declared explicitly.
		"order_line": registry.NewField("order_line", "one2many", "Order Lines", false, false, false, "sale.order.line", "", "", "", []string{}).SetRelationField("order_id"),
		// incoterm and incoterm_location are the reference sale.order fields
		// that carry the order's Incoterms selection and the named place it
		// applies to (APP-ACC-001g). They point at account.incoterms, which
		// accounting (a dependency of this module) registers.
		"incoterm":          registry.NewField("incoterm", "many2one", "Incoterm", false, false, true, "account.incoterms", "", "International Commercial Terms are a series of predefined commercial terms used in international transactions.", "", []string{}),
		"incoterm_location": registry.NewField("incoterm_location", "char", "Incoterm Location", false, false, true, "", "", "", "", []string{}),
		// effective_date is sale_stock's stored datetime: the completion date
		// of the order's FIRST completed customer delivery (min date_done over
		// its done transfers whose destination usage is 'customer'), unset
		// when the order has none. The reference declares it as a stored
		// compute; godo has no stored computes, so completePicking (inventory)
		// recomputes it when a transfer reaches done (APP-ACC-001l).
		"effective_date": registry.NewField("effective_date", "datetime", "Effective Date", false, true, true, "", "", "Completion date of the first delivery order.", "", []string{}),
		// picking_ids lists the order's transfers. The reference declares it
		// as a plain stored one2many (sale_stock adds it with no compute); its
		// inverse is stock.picking.sale_id, which APP-ACC-001k already stores.
		// godo derives every one2many from its inverse, so the flag is
		// declared unstored here as for sale.order.order_line -- the
		// fields_get store divergence (reference true because the inverse
		// column is stored, godo false) is the same recorded one2many shape,
		// not a second relationship.
		"picking_ids": registry.NewField("picking_ids", "one2many", "Transfers", false, false, false, "stock.picking", "", "", "", []string{}).SetRelationField("sale_id"),
		// delivery_count is the reference's non-stored integer compute over
		// picking_ids. It counts EVERY linked picking, whatever its state or
		// operation type -- measured on the pinned reference by cancelling one
		// of an order's transfers (the count did not move; see
		// TestSaleOrderEffectiveDateDifferential).
		"delivery_count": registry.NewField("delivery_count", "integer", "Delivery Orders", false, true, false, "", "", "", "_compute_delivery_count", []string{"picking_ids"}),
	}
	orderModel := registry.NewModel("sale.order", "sale_order", "Sales Order", "base", orderFields)
	reg.Register(orderModel)

	// Sale Order Line model
	// NewField params: name, typ, description, required, readonly, store, relation, index, help, compute, depends
	lineFields := map[string]*registry.Field{
		// Odoo 18 labels this many2one "Order Reference" (fields_get on the
		// pinned reference), not "Order". The list arch declares the field
		// without a string override, so the label comes from here.
		// order_id is required ondelete='cascade' in the reference: removing a
		// line from order_line (commands 3/5/6) deletes the line there, it does
		// not orphan it, so the one2many handler must delete rather than detach.
		"order_id":   registry.NewField("order_id", "many2one", "Order Reference", true, false, true, "sale.order", "", "", "", []string{}).SetOnDelete("cascade"),
		"product_id": registry.NewField("product_id", "many2one", "Product", false, false, true, "product.product", "", "", "", []string{}),
		"name":       registry.NewField("name", "char", "Description", true, false, true, "", "", "", "", []string{}),
		// The reference calls the ordered quantity product_uom_qty.
		"product_uom_qty": registry.NewField("product_uom_qty", "float", "Quantity", false, false, true, "", "", "", "", []string{}),
		"price_unit":      registry.NewField("price_unit", "float", "Unit Price", false, false, true, "", "", "", "", []string{}),
		// sequence, discount and price_total are declared by the order-line
		// list arch and already exist as columns. Registering them lets the
		// view parser attach their types instead of leaving them untyped.
		// price_tax is not in the arch but is a reference field and a column.
		"sequence": registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", []string{}),
		"discount": registry.NewField("discount", "float", "Discount (%)", false, false, true, "", "", "", "", []string{}),
		// These three are stored computed monetaries in the reference
		// (_compute_amount), all readonly to clients for the same reason.
		// price_tax is "Total Tax" there and sums the line's taxes; it now
		// reads the tax_id below (ACC-TAX-003).
		"price_tax":      registry.NewField("price_tax", "float", "Total Tax", false, true, true, "", "", "", "_compute_amount", []string{"tax_id"}),
		"price_total":    registry.NewField("price_total", "float", "Total", false, true, true, "", "", "", "_compute_amount", []string{"price_subtotal", "price_tax"}),
		"price_subtotal": registry.NewField("price_subtotal", "float", "Subtotal", false, true, true, "", "", "", "_compute_amount", []string{"product_uom_qty", "price_unit", "discount"}),
		// tax_id is the reference's Taxes many2many onto account.tax, under the
		// reference's own name for this model. The reference is deliberately
		// inconsistent: sale.order.line names the link tax_id, while
		// account.move.line names its own link tax_ids, so godo matches that
		// naming rather than unifying the two. price_tax is computed from the
		// linked percent taxes (ACC-TAX-003).
		"tax_id": registry.NewField("tax_id", "many2many", "Taxes", false, false, true, "account.tax", "", "", "", []string{}).
			SetRelationTable("sale_order_line_account_tax_rel", "sale_order_line_id", "account_tax_id"),
		// qty_delivered is sale_stock's stored quantity: the quantity the line's
		// done stock moves actually delivered, minus returned quantities. The
		// reference stores it, so a domain can filter, group and sort on it; godo
		// used to compute it on read, which forced every reader to recompute and
		// made the column unsearchable (APP-SALE-001). It is now a plain stored
		// float, backfilled by migration 000007 and kept current by
		// RecomputeSaleLineQtyDelivered when a linked transfer is validated,
		// cancelled or returned.
		"qty_delivered": registry.NewField("qty_delivered", "float", "Delivered Quantity", false, true, true, "", "", "", "", []string{}),
		// qty_delivered_method is the selector that decides how a delivered
		// quantity is maintained. The reference declares it as a stored
		// selection computed by _compute_qty_delivered_method with exactly
		// these four values. godo implements only the stock_move branch (see
		// sale_delivered.go) and the manual branch for everything else, so
		// 'analytic' and 'milestones' are registered for parity of the
		// selection surface but are never assigned: godo has no expense policy
		// and no milestones (APP-SALE-001d).
		"qty_delivered_method": registry.NewField("qty_delivered_method", "selection", "Method to update delivered qty", false, true, true, "", "", "", "_compute_qty_delivered_method", []string{"product_id"}).
			SetSelection("manual", "Manual", "analytic", "Analytic From Expenses", "stock_move", "Stock Moves", "milestones", "Milestones"),
		// qty_invoiced is core sale's stored quantity already invoiced for the
		// line. It is maintained by the invoice step rather than recomputed on
		// read, so it is a plain stored float here.
		"qty_invoiced": registry.NewField("qty_invoiced", "float", "Invoiced Quantity", false, true, true, "", "", "", "", []string{}),
		// invoice_status is core sale's computed status of a line. It is
		// computed on read from qty_invoiced against the ordered quantity,
		// matching the reference for a product with the default invoice_policy
		// 'order' (godo does not model invoice_policy).
		"invoice_status": registry.NewField("invoice_status", "selection", "Invoice Status", false, true, false, "", "", "", "_compute_invoice_status", []string{}).
			SetSelection("no", "Nothing to Invoice", "to invoice", "To Invoice", "invoiced", "Fully Invoiced", "upselling", "Upselling Opportunity"),
		// invoice_lines is the reference's many2many inverse of an invoice
		// line's sale_line_ids (relation sale_order_line_invoice_rel, order
		// line first, invoice line second). create_invoices writes the
		// junction, and the invoice state-change recompute reads it to keep
		// qty_invoiced current from the non-cancelled invoice lines.
		"invoice_lines": registry.NewField("invoice_lines", "many2many", "Invoice Lines", false, false, true, "account.move.line", "", "", "", []string{}).
			SetRelationTable("sale_order_line_invoice_rel", "order_line_id", "invoice_line_id"),
	}
	lineModel := registry.NewModel("sale.order.line", "sale_order_line", "Sales Order Line", "base", lineFields)
	reg.Register(lineModel)

	// sale.advance.payment.inv wizard
	//
	// The reference wizard (sale/wizard/sale_make_invoice_advance.py) carries a
	// sale_order_ids many2many, because it can invoice several orders at once.
	// Measured on the pinned reference through fields_get and its own schema:
	// type many2many, relation sale.order, string 'Sale Order', required false,
	// store true, junction sale_advance_payment_inv_sale_order_rel with columns
	// sale_advance_payment_inv_id and sale_order_id. create_invoices reads the
	// linked orders and creates their draft invoices. advance_payment_method
	// stays a writable selection so callers can pass 'delivered', matching the
	// reference wizard's get_default_advance_payment_method.
	//
	// The reference leaves the field not required, so godo does not constrain
	// it either (recorded choice). A wizard with no order still fails at
	// create_invoices time with godo's error rather than at create time.
	wizardFields := map[string]*registry.Field{
		"sale_order_ids": registry.NewField("sale_order_ids", "many2many", "Sale Order", false, false, true, "sale.order", "", "", "", []string{}).
			SetRelationTable("sale_advance_payment_inv_sale_order_rel", "sale_advance_payment_inv_id", "sale_order_id"),
		"advance_payment_method": registry.NewField("advance_payment_method", "selection", "Create Invoice", true, false, true, "", "", "", "", []string{}).
			SetSelection("delivered", "Regular invoice", "percentage", "Down payment (percentage)", "fixed", "Down payment (fixed amount)"),
	}
	reg.Register(registry.NewModel("sale.advance.payment.inv", "sale_advance_payment_inv", "Invoice Order", "base", wizardFields))

	// sale.order.cancel wizard
	//
	// Core sale shows this wizard when action_cancel is called on a non-draft
	// order without disable_cancel_warning, and only the wizard's action_cancel
	// performs the state write. godo registers the order_id the wizard reads;
	// the reference's mail.composer.mixin fields and its computed
	// display_invoice_alert have no godo counterpart and are recorded
	// divergences, so they are not invented here.
	cancelFields := map[string]*registry.Field{
		"order_id": registry.NewField("order_id", "many2one", "Sale Order", true, false, true, "sale.order", "", "", "", []string{}),
	}
	reg.Register(registry.NewModel("sale.order.cancel", "sale_order_cancel", "Sales Order Cancel", "base", cancelFields))
}
