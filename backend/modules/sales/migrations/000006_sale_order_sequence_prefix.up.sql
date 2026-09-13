-- APP-SALE-001: the pinned Odoo 18 reference names new sale orders
-- S<5 zero-padded digits>. Its ir.sequence row is name "Sales Order",
-- code "sale.order", prefix "S", padding 5 and no company, so the form is a
-- single letter followed by five digits. godo historically used "SO" in both
-- the sale_order BEFORE INSERT trigger and the seeded ir.sequence row; this
-- migration makes both produce the reference form.
--
-- Existing orders keep their names: neither statement rewrites sale_order.name.
CREATE OR REPLACE FUNCTION generate_sale_order_name()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.name IS NULL OR NEW.name = '' THEN
        NEW.name := 'S' || LPAD(nextval('sale_order_seq')::TEXT, 5, '0');
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- The trigger body changed but its binding is unchanged; re-create it so an
-- upgrade also repairs a database where the trigger itself was dropped,
-- mirroring migration 000001.
DROP TRIGGER IF EXISTS trigger_sale_order_name ON sale_order;
CREATE TRIGGER trigger_sale_order_name
    BEFORE INSERT ON sale_order
    FOR EACH ROW
    EXECUTE FUNCTION generate_sale_order_name();

-- The seeded sequence row must agree with the trigger. Guarded because a
-- core-only database may not have ir_sequence yet, or may not carry the
-- sale.order row (a fresh install applies the core seed before modules).
DO $$
BEGIN
    IF to_regclass('public.ir_sequence') IS NOT NULL THEN
        UPDATE ir_sequence SET prefix = 'S'
        WHERE code = 'sale.order' AND prefix IS DISTINCT FROM 'S';
    END IF;
END $$;
