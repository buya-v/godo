-- stock.picking.sale_id: the sale.order that launched the transfer.
--
-- The order's name already lived in origin (a char) because sale_stock wrote
-- it there, but a name string is not a link: nothing could join a picking back
-- to its order, which is what the delivery_date chain
-- (sale.order.effective_date <- order pickings) needs. sale_stock sets both
-- fields, so origin keeps its existing value and sale_id is added alongside.
--
-- Inventory does not depend on sales, so the column is created unconditionally
-- but the sale_order foreign key is added only when that table exists, the same
-- guard migration 000006 uses for stock_move.sale_line_id.
ALTER TABLE stock_picking ADD COLUMN IF NOT EXISTS sale_id INTEGER;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_schema = current_schema() AND table_name = 'sale_order')
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'stock_picking_sale_id_fkey') THEN
        ALTER TABLE stock_picking ADD CONSTRAINT stock_picking_sale_id_fkey
            FOREIGN KEY (sale_id) REFERENCES sale_order(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_stock_picking_sale_id ON stock_picking(sale_id);
