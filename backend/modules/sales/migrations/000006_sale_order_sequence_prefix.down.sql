-- Restore godo's historical prefix so a rollback returns the trigger and the
-- seeded ir.sequence row to the pre-000006 form.
CREATE OR REPLACE FUNCTION generate_sale_order_name()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.name IS NULL OR NEW.name = '' THEN
        NEW.name := 'SO' || LPAD(nextval('sale_order_seq')::TEXT, 5, '0');
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_sale_order_name ON sale_order;
CREATE TRIGGER trigger_sale_order_name
    BEFORE INSERT ON sale_order
    FOR EACH ROW
    EXECUTE FUNCTION generate_sale_order_name();

DO $$
BEGIN
    IF to_regclass('public.ir_sequence') IS NOT NULL THEN
        UPDATE ir_sequence SET prefix = 'SO'
        WHERE code = 'sale.order' AND prefix IS DISTINCT FROM 'SO';
    END IF;
END $$;
