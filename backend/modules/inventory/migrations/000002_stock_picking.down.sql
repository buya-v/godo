ALTER TABLE stock_move DROP COLUMN IF EXISTS picking_id;
DROP TABLE IF EXISTS stock_picking;
DROP TABLE IF EXISTS stock_picking_type;
