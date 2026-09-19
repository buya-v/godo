-- Reverse migration 000014: restore the godo-only many2one columns and move
-- each wizard's first linked transfer back into picking_id, then drop the
-- reference's junction table.
ALTER TABLE stock_backorder_confirmation ADD COLUMN IF NOT EXISTS picking_id INTEGER;
ALTER TABLE stock_backorder_confirmation ADD COLUMN IF NOT EXISTS company_id INTEGER;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'stock_backorder_confirmation_picking_id_fkey') THEN
        ALTER TABLE stock_backorder_confirmation
            ADD CONSTRAINT stock_backorder_confirmation_picking_id_fkey
            FOREIGN KEY (picking_id) REFERENCES stock_picking(id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'stock_backorder_confirmation_company_id_fkey') THEN
        ALTER TABLE stock_backorder_confirmation
            ADD CONSTRAINT stock_backorder_confirmation_company_id_fkey
            FOREIGN KEY (company_id) REFERENCES res_company(id) ON DELETE SET NULL;
    END IF;
END $$;

UPDATE stock_backorder_confirmation w
SET picking_id = r.stock_picking_id
FROM (
    SELECT DISTINCT ON (stock_backorder_confirmation_id)
           stock_backorder_confirmation_id, stock_picking_id
    FROM stock_picking_backorder_rel
    ORDER BY stock_backorder_confirmation_id, stock_picking_id
) r
WHERE w.id = r.stock_backorder_confirmation_id
  AND w.picking_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_stock_backorder_confirmation_picking
    ON stock_backorder_confirmation(picking_id);

DROP TABLE IF EXISTS stock_picking_backorder_rel;
