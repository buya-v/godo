DROP INDEX IF EXISTS idx_stock_picking_sale_id;
ALTER TABLE stock_picking DROP CONSTRAINT IF EXISTS stock_picking_sale_id_fkey;
ALTER TABLE stock_picking DROP COLUMN IF EXISTS sale_id;
