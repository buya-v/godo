DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'stock_location' AND column_name = 'location_id') THEN
        IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                       WHERE table_name = 'stock_location' AND column_name = 'parent_id') THEN
            ALTER TABLE stock_location RENAME COLUMN location_id TO parent_id;
        END IF;
    END IF;
END $$;
