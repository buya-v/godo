-- Sales Module Tables

-- Sales Order Table
CREATE TABLE IF NOT EXISTS sale_order (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    date_order TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    state VARCHAR(50) DEFAULT 'draft',
    amount_untaxed NUMERIC(15, 2) DEFAULT 0.0,
    amount_tax NUMERIC(15, 2) DEFAULT 0.0,
    amount_total NUMERIC(15, 2) DEFAULT 0.0,
    user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    note TEXT,
    validity_date DATE,
    payment_term_id INTEGER,
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_sale_order_partner ON sale_order(partner_id);
CREATE INDEX IF NOT EXISTS idx_sale_order_user ON sale_order(user_id);
CREATE INDEX IF NOT EXISTS idx_sale_order_state ON sale_order(state);
CREATE INDEX IF NOT EXISTS idx_sale_order_date ON sale_order(date_order);
CREATE INDEX IF NOT EXISTS idx_sale_order_company ON sale_order(company_id);
CREATE INDEX IF NOT EXISTS idx_sale_order_name ON sale_order(name);

-- Sales Order Line Table
CREATE TABLE IF NOT EXISTS sale_order_line (
    id SERIAL PRIMARY KEY,
    order_id INTEGER NOT NULL REFERENCES sale_order(id) ON DELETE CASCADE,
    product_id INTEGER REFERENCES product_product(id) ON DELETE SET NULL,
    name TEXT NOT NULL,
    sequence INTEGER DEFAULT 10,
    product_uom_qty NUMERIC(15, 4) DEFAULT 1.0,
    price_unit NUMERIC(15, 2) DEFAULT 0.0,
    discount NUMERIC(5, 2) DEFAULT 0.0,
    price_subtotal NUMERIC(15, 2) DEFAULT 0.0,
    price_tax NUMERIC(15, 2) DEFAULT 0.0,
    price_total NUMERIC(15, 2) DEFAULT 0.0,
    product_uom_id INTEGER,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_sale_order_line_order ON sale_order_line(order_id);
CREATE INDEX IF NOT EXISTS idx_sale_order_line_product ON sale_order_line(product_id);
CREATE INDEX IF NOT EXISTS idx_sale_order_line_sequence ON sale_order_line(sequence);

-- Create sequence for sale order names
CREATE SEQUENCE IF NOT EXISTS sale_order_seq START 1;

-- Function to generate sale order name
CREATE OR REPLACE FUNCTION generate_sale_order_name()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.name IS NULL OR NEW.name = '' THEN
        NEW.name := 'SO' || LPAD(nextval('sale_order_seq')::TEXT, 5, '0');
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Trigger for auto-generating sale order name
DROP TRIGGER IF EXISTS trigger_sale_order_name ON sale_order;
CREATE TRIGGER trigger_sale_order_name
    BEFORE INSERT ON sale_order
    FOR EACH ROW
    EXECUTE FUNCTION generate_sale_order_name();
