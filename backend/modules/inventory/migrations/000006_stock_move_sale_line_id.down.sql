ALTER TABLE stock_move DROP CONSTRAINT IF EXISTS stock_move_sale_line_id_fkey;
DROP INDEX IF EXISTS idx_stock_move_sale_line;
ALTER TABLE stock_move DROP COLUMN IF EXISTS sale_line_id;
