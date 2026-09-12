DROP TRIGGER IF EXISTS trigger_product_product_is_storable ON product_product;
DROP FUNCTION IF EXISTS product_product_reset_is_storable();
ALTER TABLE product_product DROP COLUMN IF EXISTS is_storable;
