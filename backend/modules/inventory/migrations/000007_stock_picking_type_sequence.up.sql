-- The reference gives every operation type its own ir.sequence
-- (stock.picking.type.sequence_id) and derives stock.picking.name from it:
-- picking_type_id.sequence_id.next_by_id(). The sequence prefix carries the
-- warehouse code, so a delivery reads WH/OUT/00021 and a receipt WH/IN/00021.
-- godo modelled only a free-text sequence_code on the type and left pickings
-- named by hand, which is why the sale delivery and return tests recorded
-- divergent transfer names.
--
-- Model the link the reference has so create (the computed default), sale
-- deliveries and returns all draw from the same per-type counter.

ALTER TABLE stock_picking_type ADD COLUMN IF NOT EXISTS sequence_id INTEGER
    REFERENCES ir_sequence(id) ON DELETE SET NULL;

-- The seeded sequences carry the reference's own WH form: godo's two default
-- types have no warehouse, and the reference's base warehouse is WH, so its
-- delivery sequence prefix is WH/OUT/ and its receipt sequence WH/IN/.
UPDATE ir_sequence SET prefix = 'WH/IN/' WHERE code = 'stock.picking.in';
UPDATE ir_sequence SET prefix = 'WH/OUT/' WHERE code = 'stock.picking.out';

-- Wire the default operation types to those sequences, leaving any type a
-- user already configured alone.
UPDATE stock_picking_type t SET sequence_id = s.id
  FROM ir_sequence s
 WHERE t.code = 'incoming' AND s.code = 'stock.picking.in' AND t.sequence_id IS NULL;

UPDATE stock_picking_type t SET sequence_id = s.id
  FROM ir_sequence s
 WHERE t.code = 'outgoing' AND s.code = 'stock.picking.out' AND t.sequence_id IS NULL;
