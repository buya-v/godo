ALTER TABLE stock_picking_type DROP COLUMN IF EXISTS sequence_id;

UPDATE ir_sequence SET prefix = 'IN' WHERE code = 'stock.picking.in';
UPDATE ir_sequence SET prefix = 'OUT' WHERE code = 'stock.picking.out';
