-- Odoo names the ordered quantity product_uom_qty. Scoped to sale_order_line
-- deliberately: stock_move and stock_quant also carry a `quantity` column and
-- they mean different things, so this names the table rather than sweeping the
-- column name across the schema.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'sale_order_line' AND column_name = 'quantity') THEN
        IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                       WHERE table_name = 'sale_order_line' AND column_name = 'product_uom_qty') THEN
            ALTER TABLE sale_order_line RENAME COLUMN quantity TO product_uom_qty;
        END IF;
    END IF;
END $$;
