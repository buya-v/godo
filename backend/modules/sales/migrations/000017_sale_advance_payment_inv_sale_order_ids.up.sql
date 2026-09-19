-- APP-SALE-001f: sale.advance.payment.inv takes the reference's
-- sale_order_ids many2many in place of godo's sale_order_id many2one. The
-- reference (measured through fields_get and its own schema) exposes
-- sale_order_ids as a many2many to sale.order whose junction is
-- sale_advance_payment_inv_sale_order_rel(sale_advance_payment_inv_id,
-- sale_order_id), primary key on both columns and ON DELETE CASCADE on each.
-- The field is NOT required in the reference, so godo declares no required
-- constraint either. This migration creates the junction, copies every
-- existing wizard row's sale_order_id into it so no row loses its order, then
-- drops the now-unused column (which drops its dependent index with it).

CREATE TABLE IF NOT EXISTS sale_advance_payment_inv_sale_order_rel (
    sale_advance_payment_inv_id INTEGER NOT NULL REFERENCES sale_advance_payment_inv(id) ON DELETE CASCADE,
    sale_order_id INTEGER NOT NULL REFERENCES sale_order(id) ON DELETE CASCADE,
    PRIMARY KEY (sale_advance_payment_inv_id, sale_order_id)
);

-- Copy before dropping. Guarded so a fresh database (where 000004 created the
-- column but no wizard row exists yet) and an upgraded one both succeed.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'sale_advance_payment_inv'
                 AND column_name = 'sale_order_id') THEN
        INSERT INTO sale_advance_payment_inv_sale_order_rel (sale_advance_payment_inv_id, sale_order_id)
        SELECT id, sale_order_id
          FROM sale_advance_payment_inv
         WHERE sale_order_id IS NOT NULL
        ON CONFLICT DO NOTHING;
    END IF;
END $$;

ALTER TABLE sale_advance_payment_inv DROP COLUMN IF EXISTS sale_order_id;
