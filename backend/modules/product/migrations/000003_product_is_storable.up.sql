-- Odoo's product.template declares is_storable ("Track Inventory") as a stored
-- boolean computed from type: it defaults to false on product.product
-- (product.template.is_storable default=False) and _compute_is_storable forces
-- it back to false whenever a product leaves the "consu" type, while every
-- other write (including setting is_storable=true on a service product and any
-- unrelated field) leaves the stored value alone. godo's product_product table
-- had no such column, so every stocked product was indistinguishable from a
-- service.
--
-- godo's product.product is a flat model (the reference's product.template
-- fields live on it directly), so the field is a plain stored boolean. The
-- reference's type-driven reset is a compute dependency; here it is enforced by
-- a BEFORE UPDATE trigger that fires only when type actually changes to a value
-- other than 'consu'. That matches the reference exactly on create and on
-- writes that do not change type, where a compute could not tell an explicit
-- write apart from a recompute.
ALTER TABLE product_product ADD COLUMN IF NOT EXISTS is_storable BOOLEAN DEFAULT FALSE;

CREATE OR REPLACE FUNCTION product_product_reset_is_storable()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.type IS DISTINCT FROM OLD.type AND NEW.type IS DISTINCT FROM 'consu' THEN
        NEW.is_storable := FALSE;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_product_product_is_storable ON product_product;
CREATE TRIGGER trigger_product_product_is_storable
    BEFORE UPDATE ON product_product
    FOR EACH ROW
    EXECUTE FUNCTION product_product_reset_is_storable();
