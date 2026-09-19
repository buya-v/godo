-- Reverse REF-001f: restore the godo-only product.category.active and
-- product.category.description columns. The up migration discards no non-default
-- data (the single category row had active = true and a NULL description), so
-- restored rows default to active = true and a NULL description; prior false
-- values cannot be reconstructed and none existed.
ALTER TABLE product_category ADD COLUMN IF NOT EXISTS active BOOLEAN DEFAULT TRUE;
ALTER TABLE product_category ADD COLUMN IF NOT EXISTS description TEXT;

-- The up migration only removed field tags from any arch that named the two
-- columns; restoring the exact tags is not possible and the module XML ships
-- the category list view without them, so re-adding columns is sufficient.
