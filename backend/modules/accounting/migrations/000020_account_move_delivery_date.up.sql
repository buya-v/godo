-- APP-ACC-001m: carry the delivery date onto the invoice.
--
-- The pinned reference (account/models/account_move.py) declares
-- delivery_date = fields.Date(string='Delivery Date', copy=False, store=True,
-- compute='_compute_delivery_date', inverse='_inverse_delivery_date',
-- precompute=True, readonly=False) whose base compute body is just `pass`;
-- sale_stock/models/account_move.py overrides it with
-- @api.depends('line_ids.sale_line_ids.order_id.effective_date'), mapping the
-- invoice lines' sale orders' effective_date, dropping the falsy ones and
-- assigning max() only when truthy. sale_stock's sale.order._prepare_invoice
-- also writes invoice_vals['delivery_date'] = self.effective_date at creation.
--
-- godo has no stored computes, so the column is written by the two paths that
-- mirror the reference: createInvoiceFromWizard copies the order's
-- effective_date at creation, and recomputeSaleOrderEffectiveDate refreshes an
-- invoice already linked to the order when effective_date changes. This
-- migration adds the stored column only.
ALTER TABLE account_move ADD COLUMN IF NOT EXISTS delivery_date DATE;

COMMENT ON COLUMN account_move.delivery_date IS
    'Delivery Date (account.move.delivery_date)';
