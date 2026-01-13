-- Drop Sales Module Tables

DROP TRIGGER IF EXISTS trigger_sale_order_name ON sale_order;
DROP FUNCTION IF EXISTS generate_sale_order_name();
DROP SEQUENCE IF EXISTS sale_order_seq;
DROP TABLE IF EXISTS sale_order_line;
DROP TABLE IF EXISTS sale_order;
