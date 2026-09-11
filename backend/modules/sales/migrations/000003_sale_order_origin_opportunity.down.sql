ALTER TABLE sale_order DROP CONSTRAINT IF EXISTS sale_order_opportunity_id_fkey;
ALTER TABLE sale_order DROP COLUMN IF EXISTS opportunity_id;
ALTER TABLE sale_order DROP COLUMN IF EXISTS origin;
