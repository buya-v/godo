package models

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/jackc/pgx/v5"
)

const (
	saleOrderCancelModel = "sale.order.cancel"
	saleOrderCancelTable = "sale_order_cancel"
	saleOrderTypeName    = "Sales Order"
)

// registerSaleCancelMethods registers the confirm step of the sale.order.cancel
// wizard. The reference's wizard action_cancel delegates to
// order_id.with_context(disable_cancel_warning=True).action_cancel(), which is
// always the direct cancel path, so the wizard confirms the cancellation the
// sale.order action only announced.
func registerSaleCancelMethods(dbPool *db.Pool, reg *registry.Registry) {
	if reg == nil || !reg.Exists(saleOrderCancelModel) {
		return
	}
	methodRegistry := registry.GetMethodRegistry()
	methodRegistry.Register(saleOrderCancelModel, "action_cancel", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		pool := poolFor(ctx, dbPool)
		for _, id := range ids {
			orderID, err := saleOrderCancelOrderID(ctx, pool, id)
			if err != nil {
				return nil, err
			}
			if _, err := cancelSaleOrders(ctx, pool, reg, []int64{orderID}); err != nil {
				return nil, err
			}
		}
		return true, nil
	})
}

// saleOrderCancelOrderID reads the sale order a wizard record cancels.
func saleOrderCancelOrderID(ctx context.Context, pool *db.Pool, wizardID int64) (int64, error) {
	var orderID sql.NullInt64
	err := pool.QueryRow(ctx,
		`SELECT order_id FROM `+saleOrderCancelTable+` WHERE id = $1`, wizardID).Scan(&orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: fmt.Sprintf("sale.order.cancel record %d does not exist", wizardID),
		}
	}
	if err != nil {
		return 0, fmt.Errorf("failed to load sale.order.cancel %d: %w", wizardID, err)
	}
	if !orderID.Valid || orderID.Int64 == 0 {
		return 0, &operations.ClassifiedError{
			Class:   operations.OdooUserError,
			Message: fmt.Sprintf("sale.order.cancel record %d has no sale order", wizardID),
		}
	}
	return orderID.Int64, nil
}

// cancelSaleOrders performs the direct cancel the reference's _action_cancel
// does: it cancels the order's draft invoices (account.move.button_cancel),
// cancels the order's transfers that are not done (sale_stock, which frees
// their reservations) and writes state 'cancel'. It is the path taken both for
// a draft order and for any caller passing disable_cancel_warning.
func cancelSaleOrders(ctx context.Context, pool *db.Pool, reg *registry.Registry, ids []int64) (interface{}, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if err := cancelSaleOrderDeliveries(ctx, pool, reg, ids); err != nil {
		return nil, fmt.Errorf("failed to cancel sale order deliveries: %w", err)
	}
	if err := cancelSaleOrderDraftInvoices(ctx, pool, reg, ids); err != nil {
		return nil, err
	}
	if err := operations.Write(ctx, pool, reg, nil, nil, "sale.order", "sale_order", ids,
		map[string]interface{}{"state": "cancel"}); err != nil {
		return nil, fmt.Errorf("failed to cancel sale orders: %w", err)
	}
	return true, nil
}

// cancelSaleOrderDraftInvoices is the first half of the reference's
// sale.order._action_cancel: `self.invoice_ids.filtered(lambda inv: inv.state
// == 'draft'); inv.button_cancel()`. godo links an invoice to its order through
// the invoice_origin create_invoices wrote, because it has no sale_line_ids
// link. Only draft invoices are selected, so a posted invoice keeps its state
// and the quantity it invoiced stays on the order lines.
func cancelSaleOrderDraftInvoices(ctx context.Context, pool *db.Pool, reg *registry.Registry, orderIDs []int64) error {
	if reg == nil || !reg.Exists(accountMoveModel) || len(orderIDs) == 0 {
		return nil
	}
	namesByOrder, err := saleOrderNamesByID(ctx, pool, orderIDs)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(namesByOrder))
	ordersByName := make(map[string][]int64, len(namesByOrder))
	for id, name := range namesByOrder {
		if name == "" {
			continue
		}
		names = append(names, name)
		ordersByName[name] = append(ordersByName[name], id)
	}
	if len(names) == 0 {
		return nil
	}
	moveIDs, draftOrigins, err := saleOrderDraftInvoiceIDs(ctx, pool, names)
	if err != nil {
		return err
	}
	if len(moveIDs) == 0 {
		return nil
	}
	if err := cancelAccountMoves(ctx, pool, reg, moveIDs); err != nil {
		return err
	}
	// The reference recomputes qty_invoiced from the remaining (non-cancelled)
	// invoice lines. A godo invoice carries no link back to the order line, so
	// the quantity a cancelled draft invoice recorded is dropped by zeroing the
	// lines of the orders it covered. An order that also has a posted invoice is
	// skipped: without the link godo cannot tell which lines that invoice
	// covered, and zeroing them would discard a posted contribution.
	postedOrigins, err := saleOrderPostedInvoiceOrigins(ctx, pool, names)
	if err != nil {
		return err
	}
	resetIDs := saleOrdersToResetQtyInvoiced(ordersByName, draftOrigins, postedOrigins)
	if len(resetIDs) == 0 {
		return nil
	}
	if _, err := pool.Exec(ctx,
		`UPDATE `+saleOrderLineTable+` SET qty_invoiced = 0 WHERE order_id = ANY($1)`, resetIDs); err != nil {
		return fmt.Errorf("failed to reset qty_invoiced on the cancelled orders' lines: %w", err)
	}
	return nil
}

// saleOrdersToResetQtyInvoiced returns the ids of the orders whose cancelled
// draft invoices should drop their lines' qty_invoiced. An order that also has
// a posted invoice is left out: without an invoice-to-order-line link godo
// cannot tell which lines that invoice covered, and zeroing them would discard
// a posted contribution. The result is sorted so callers and tests see a stable
// order.
func saleOrdersToResetQtyInvoiced(ordersByName map[string][]int64, draftOrigins, postedOrigins map[string]bool) []int64 {
	var ids []int64
	for name := range draftOrigins {
		if postedOrigins[name] {
			continue
		}
		ids = append(ids, ordersByName[name]...)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// saleOrderNamesByID reads each order's name, which is what its invoices carry
// as invoice_origin.
func saleOrderNamesByID(ctx context.Context, pool *db.Pool, ids []int64) (map[int64]string, error) {
	rows, err := pool.Query(ctx, `SELECT id, COALESCE(name, '') FROM `+saleOrderTable+` WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to read sale order names: %w", err)
	}
	defer rows.Close()
	names := make(map[int64]string, len(ids))
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("failed to scan sale order name: %w", err)
		}
		names[id] = name
	}
	return names, rows.Err()
}

// saleOrderDraftInvoiceIDs returns the ids of the orders' draft customer
// invoices and the set of order names that have at least one of them.
func saleOrderDraftInvoiceIDs(ctx context.Context, pool *db.Pool, names []string) ([]int64, map[string]bool, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, COALESCE(invoice_origin, '') FROM `+accountMoveTable+`
		 WHERE move_type = 'out_invoice' AND state = 'draft' AND invoice_origin = ANY($1)`, names)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read draft sale order invoices: %w", err)
	}
	defer rows.Close()
	var ids []int64
	origins := map[string]bool{}
	for rows.Next() {
		var id int64
		var origin string
		if err := rows.Scan(&id, &origin); err != nil {
			return nil, nil, fmt.Errorf("failed to scan draft sale order invoice: %w", err)
		}
		ids = append(ids, id)
		origins[origin] = true
	}
	return ids, origins, rows.Err()
}

// saleOrderPostedInvoiceOrigins returns the order names that have an invoice
// that is neither draft nor cancelled (a posted invoice in the reference
// vocabulary, including any state the reference adds upstream).
func saleOrderPostedInvoiceOrigins(ctx context.Context, pool *db.Pool, names []string) (map[string]bool, error) {
	rows, err := pool.Query(ctx,
		`SELECT DISTINCT COALESCE(invoice_origin, '') FROM `+accountMoveTable+`
		 WHERE move_type = 'out_invoice' AND state NOT IN ('draft', 'cancel') AND invoice_origin = ANY($1)`, names)
	if err != nil {
		return nil, fmt.Errorf("failed to read posted sale order invoices: %w", err)
	}
	defer rows.Close()
	origins := map[string]bool{}
	for rows.Next() {
		var origin string
		if err := rows.Scan(&origin); err != nil {
			return nil, fmt.Errorf("failed to scan posted sale order invoice: %w", err)
		}
		origins[origin] = true
	}
	return origins, rows.Err()
}

// saleCancelWarningDisabled reports whether the call context carries the
// reference's disable_cancel_warning, which skips the cancel wizard.
func saleCancelWarningDisabled(kwargs map[string]interface{}) bool {
	callContext, _ := kwargs["context"].(map[string]interface{})
	disabled, _ := callContext["disable_cancel_warning"].(bool)
	return disabled
}

// saleOrderCancelWizardNeeded reports whether the reference's
// _show_cancel_wizard returns True: any non-draft order in the recordset.
func saleOrderCancelWizardNeeded(states []string) bool {
	for _, state := range states {
		if state != "draft" {
			return true
		}
	}
	return false
}

// saleOrderStates reads the state of each id.
func saleOrderStates(ctx context.Context, pool *db.Pool, ids []int64) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT state FROM sale_order WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to read sale order states: %w", err)
	}
	defer rows.Close()
	var states []string
	for rows.Next() {
		var state sql.NullString
		if err := rows.Scan(&state); err != nil {
			return nil, fmt.Errorf("failed to scan sale order state: %w", err)
		}
		states = append(states, state.String)
	}
	return states, rows.Err()
}

// saleOrdersLocked reports whether any of the orders is locked, which is the
// reference's `any(order.locked for order in self)` guard at the top of
// action_cancel. Odoo stores the column nullable and reads NULL as False.
func saleOrdersLocked(ctx context.Context, pool *db.Pool, ids []int64) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	var locked bool
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(bool_or(COALESCE(locked, false)), false) FROM sale_order WHERE id = ANY($1)`, ids).Scan(&locked); err != nil {
		return false, fmt.Errorf("failed to read sale order lock state: %w", err)
	}
	return locked, nil
}

// saleOrderCancelAction is the act_window the reference returns from
// sale.order.action_cancel when the cancel wizard is shown. The reference also
// sets view_id and, because it has a mail subsystem, default_template_id and
// default_email_layout_xmlid; godo has neither, so those are recorded
// divergences rather than empty keys.
func saleOrderCancelAction(orderID int64) map[string]interface{} {
	return map[string]interface{}{
		"name":      "Cancel " + saleOrderTypeName,
		"type":      "ir.actions.act_window",
		"res_model": saleOrderCancelModel,
		"view_mode": "form",
		"target":    "new",
		"context": map[string]interface{}{
			"default_order_id":    orderID,
			"mark_so_as_canceled": true,
			"model_description":   saleOrderTypeName,
		},
	}
}

// saleOrderEnsureOne mirrors the reference's self.ensure_one() when the cancel
// wizard is shown: the wizard action can describe only one order.
func saleOrderEnsureOne(ids []int64) error {
	if len(ids) == 1 {
		return nil
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf("%d", id))
	}
	return &operations.ClassifiedError{
		Class:   operations.OdooValueError,
		Message: "Expected singleton: sale.order(" + strings.Join(parts, ", ") + ")",
	}
}
