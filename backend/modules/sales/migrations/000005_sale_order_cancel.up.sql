-- sale.order.cancel is core sale's transient cancel wizard. The reference
-- returns a form act_window for this model from sale.order.action_cancel when
-- a non-draft order is cancelled without disable_cancel_warning, and only the
-- wizard's action_cancel performs the state write (delegating back to
-- sale.order action_cancel with disable_cancel_warning set).
--
-- godo models the order_id the wizard's action_cancel reads. The reference
-- wizard also inherits mail.composer.mixin (author_id, recipient_ids,
-- template_id, subject, body) and computes display_invoice_alert; godo has no
-- mail subsystem, so those fields are a recorded divergence rather than
-- invented here.
CREATE TABLE IF NOT EXISTS sale_order_cancel (
    id SERIAL PRIMARY KEY,
    order_id INTEGER REFERENCES sale_order(id) ON DELETE CASCADE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_sale_order_cancel_order ON sale_order_cancel(order_id);
