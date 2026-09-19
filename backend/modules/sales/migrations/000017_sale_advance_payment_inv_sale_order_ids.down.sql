-- Reverses 000017: the wizard is a single-order many2one again. The column is
-- restored and backfilled from the junction, taking one order per wizard (the
-- lowest sale_order_id) because a many2one cannot represent several; the
-- junction is then dropped.
ALTER TABLE sale_advance_payment_inv
    ADD COLUMN IF NOT EXISTS sale_order_id INTEGER REFERENCES sale_order(id) ON DELETE CASCADE;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_name = 'sale_advance_payment_inv_sale_order_rel') THEN
        UPDATE sale_advance_payment_inv w
           SET sale_order_id = rel.sale_order_id
          FROM (
              SELECT sale_advance_payment_inv_id, MIN(sale_order_id) AS sale_order_id
                FROM sale_advance_payment_inv_sale_order_rel
               GROUP BY sale_advance_payment_inv_id
          ) rel
         WHERE w.id = rel.sale_advance_payment_inv_id
           AND w.sale_order_id IS DISTINCT FROM rel.sale_order_id;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_sale_advance_payment_inv_order ON sale_advance_payment_inv(sale_order_id);

DROP TABLE IF EXISTS sale_advance_payment_inv_sale_order_rel;
