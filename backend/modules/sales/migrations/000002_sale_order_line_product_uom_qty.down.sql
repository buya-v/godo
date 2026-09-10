DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'sale_order_line' AND column_name = 'product_uom_qty') THEN
        IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                       WHERE table_name = 'sale_order_line' AND column_name = 'quantity') THEN
            ALTER TABLE sale_order_line RENAME COLUMN product_uom_qty TO quantity;
        END IF;
    END IF;
END $$;
