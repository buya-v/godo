-- stock.backorder.confirmation.pick_ids: the reference wizard's many2many
-- onto stock.picking.
--
-- godo modelled the single-transfer slice with picking_id and carried a
-- company_id the reference does not declare on this model. This migration
-- moves the transfer relation to the reference's own junction table
-- (stock_picking_backorder_rel, stock_backorder_confirmation_id ->
-- stock_picking_id), copies every existing wizard's picking_id into it so no
-- wizard row loses its transfer, and then drops the two godo-only columns.
CREATE TABLE IF NOT EXISTS stock_picking_backorder_rel (
    stock_backorder_confirmation_id INTEGER NOT NULL REFERENCES stock_backorder_confirmation(id) ON DELETE CASCADE,
    stock_picking_id INTEGER NOT NULL REFERENCES stock_picking(id) ON DELETE CASCADE,
    PRIMARY KEY (stock_backorder_confirmation_id, stock_picking_id)
);

-- The reference carries the reverse index too; both junction columns are NOT
-- NULL and the pair above is the primary key.
CREATE INDEX IF NOT EXISTS stock_picking_backorder_rel_stock_picking_id_stock_backorde_idx
    ON stock_picking_backorder_rel(stock_picking_id, stock_backorder_confirmation_id);

INSERT INTO stock_picking_backorder_rel (stock_backorder_confirmation_id, stock_picking_id)
SELECT id, picking_id
FROM stock_backorder_confirmation
WHERE picking_id IS NOT NULL
ON CONFLICT DO NOTHING;

DROP INDEX IF EXISTS idx_stock_backorder_confirmation_picking;
ALTER TABLE stock_backorder_confirmation DROP COLUMN IF EXISTS picking_id;
ALTER TABLE stock_backorder_confirmation DROP COLUMN IF EXISTS company_id;
