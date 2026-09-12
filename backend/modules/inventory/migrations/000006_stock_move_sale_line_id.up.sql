-- sale_stock stamps every delivery move with the sale.order.line it fulfils
-- (stock.move.sale_line_id, many2one sale.order.line, "Sale Line"), which is
-- what sale.order.line.qty_delivered sums after the delivery is done. godo
-- created delivery moves with only the order name in `reference`, so a move
-- had no link back to its line.
--
-- The inventory module does not depend on sales, so the column is created here
-- and the sale_order_line foreign key is added only when that table is present
-- -- the same guarded pattern as sales 000003 for crm_lead. On a fresh database
-- where inventory is installed before sales the constraint is skipped and the
-- column stays a plain INTEGER.
ALTER TABLE stock_move ADD COLUMN IF NOT EXISTS sale_line_id INTEGER;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_schema = 'public' AND table_name = 'sale_order_line')
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'stock_move_sale_line_id_fkey') THEN
        ALTER TABLE stock_move ADD CONSTRAINT stock_move_sale_line_id_fkey
            FOREIGN KEY (sale_line_id) REFERENCES sale_order_line(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_stock_move_sale_line ON stock_move(sale_line_id);
