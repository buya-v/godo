DROP TABLE IF EXISTS stock_return_picking_line;
DROP TABLE IF EXISTS stock_return_picking;
ALTER TABLE stock_move DROP COLUMN IF EXISTS origin_returned_move_id;
ALTER TABLE stock_picking DROP COLUMN IF EXISTS return_id;
ALTER TABLE stock_picking_type DROP COLUMN IF EXISTS return_picking_type_id;
