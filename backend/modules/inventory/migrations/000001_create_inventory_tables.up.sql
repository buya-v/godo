-- Inventory Module Tables

-- Stock Location Table
CREATE TABLE IF NOT EXISTS stock_location (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    complete_name VARCHAR(512),
    location_id INTEGER REFERENCES stock_location(id) ON DELETE SET NULL,
    usage VARCHAR(50) DEFAULT 'internal',
    active BOOLEAN DEFAULT TRUE,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_stock_location_parent ON stock_location(location_id);
CREATE INDEX IF NOT EXISTS idx_stock_location_usage ON stock_location(usage);
CREATE INDEX IF NOT EXISTS idx_stock_location_company ON stock_location(company_id);
CREATE INDEX IF NOT EXISTS idx_stock_location_active ON stock_location(active);

-- Stock Warehouse Table
CREATE TABLE IF NOT EXISTS stock_warehouse (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(10) NOT NULL,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_stock_warehouse_company ON stock_warehouse(company_id);
CREATE INDEX IF NOT EXISTS idx_stock_warehouse_code ON stock_warehouse(code);

-- Stock Move Table
CREATE TABLE IF NOT EXISTS stock_move (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    product_id INTEGER NOT NULL REFERENCES product_product(id) ON DELETE RESTRICT,
    product_uom_qty NUMERIC(15, 4) DEFAULT 0.0,
    quantity NUMERIC(15, 4) DEFAULT 0.0,
    location_id INTEGER NOT NULL REFERENCES stock_location(id) ON DELETE RESTRICT,
    location_dest_id INTEGER NOT NULL REFERENCES stock_location(id) ON DELETE RESTRICT,
    date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    state VARCHAR(50) DEFAULT 'draft',
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    reference VARCHAR(255),
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_stock_move_product ON stock_move(product_id);
CREATE INDEX IF NOT EXISTS idx_stock_move_location ON stock_move(location_id);
CREATE INDEX IF NOT EXISTS idx_stock_move_location_dest ON stock_move(location_dest_id);
CREATE INDEX IF NOT EXISTS idx_stock_move_state ON stock_move(state);
CREATE INDEX IF NOT EXISTS idx_stock_move_date ON stock_move(date);
CREATE INDEX IF NOT EXISTS idx_stock_move_company ON stock_move(company_id);

-- Stock Quant Table (on-hand inventory)
CREATE TABLE IF NOT EXISTS stock_quant (
    id SERIAL PRIMARY KEY,
    product_id INTEGER NOT NULL REFERENCES product_product(id) ON DELETE CASCADE,
    location_id INTEGER NOT NULL REFERENCES stock_location(id) ON DELETE CASCADE,
    quantity NUMERIC(15, 4) DEFAULT 0.0,
    reserved_quantity NUMERIC(15, 4) DEFAULT 0.0,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    UNIQUE(product_id, location_id)
);

CREATE INDEX IF NOT EXISTS idx_stock_quant_product ON stock_quant(product_id);
CREATE INDEX IF NOT EXISTS idx_stock_quant_location ON stock_quant(location_id);
CREATE INDEX IF NOT EXISTS idx_stock_quant_company ON stock_quant(company_id);

-- Insert default locations
INSERT INTO stock_location (name, complete_name, usage, active) VALUES
    ('Physical Locations', 'Physical Locations', 'view', TRUE),
    ('Partner Locations', 'Partner Locations', 'view', TRUE),
    ('Virtual Locations', 'Virtual Locations', 'view', TRUE)
ON CONFLICT DO NOTHING;

INSERT INTO stock_location (name, complete_name, location_id, usage, active)
SELECT 'Stock', 'Physical Locations/Stock', id, 'internal', TRUE
FROM stock_location WHERE name = 'Physical Locations'
ON CONFLICT DO NOTHING;

INSERT INTO stock_location (name, complete_name, location_id, usage, active)
SELECT 'Customers', 'Partner Locations/Customers', id, 'customer', TRUE
FROM stock_location WHERE name = 'Partner Locations'
ON CONFLICT DO NOTHING;

INSERT INTO stock_location (name, complete_name, location_id, usage, active)
SELECT 'Vendors', 'Partner Locations/Vendors', id, 'supplier', TRUE
FROM stock_location WHERE name = 'Partner Locations'
ON CONFLICT DO NOTHING;

INSERT INTO stock_location (name, complete_name, location_id, usage, active)
SELECT 'Inventory Adjustment', 'Virtual Locations/Inventory Adjustment', id, 'inventory', TRUE
FROM stock_location WHERE name = 'Virtual Locations'
ON CONFLICT DO NOTHING;
