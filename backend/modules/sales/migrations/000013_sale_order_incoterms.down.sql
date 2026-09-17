-- Reverses 000013: an order no longer stores an Incoterms selection or the
-- named place it applies to.
DROP INDEX IF EXISTS idx_sale_order_incoterm;
ALTER TABLE sale_order DROP CONSTRAINT IF EXISTS sale_order_incoterm_id_fkey;
ALTER TABLE sale_order DROP COLUMN IF EXISTS incoterm_location;
ALTER TABLE sale_order DROP COLUMN IF EXISTS incoterm_id;
