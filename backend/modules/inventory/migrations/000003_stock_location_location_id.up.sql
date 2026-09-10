-- Odoo names a location's parent link location_id, not parent_id. The module's
-- 000001 migration now creates the new name directly, so this only has to move
-- databases where inventory was already installed.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'stock_location' AND column_name = 'parent_id') THEN
        IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                       WHERE table_name = 'stock_location' AND column_name = 'location_id') THEN
            ALTER TABLE stock_location RENAME COLUMN parent_id TO location_id;
        END IF;
    END IF;
END $$;
