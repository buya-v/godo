-- Product Management Tables

-- Product Categories Table
CREATE TABLE IF NOT EXISTS product_category (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    parent_id INTEGER REFERENCES product_category(id) ON DELETE SET NULL,
    active BOOLEAN DEFAULT TRUE,
    description TEXT,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_product_category_parent ON product_category(parent_id);
CREATE INDEX IF NOT EXISTS idx_product_category_name ON product_category(name);

-- Unit of Measure Category Table
CREATE TABLE IF NOT EXISTS product_uom_categ (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_product_uom_categ_name ON product_uom_categ(name);

-- Unit of Measure Table
CREATE TABLE IF NOT EXISTS product_uom (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    category_id INTEGER REFERENCES product_uom_categ(id) ON DELETE SET NULL,
    factor NUMERIC(10, 2) DEFAULT 1.0,
    uom_type VARCHAR(50) DEFAULT 'reference',
    rounding NUMERIC(10, 6) DEFAULT 0.01,
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_product_uom_category ON product_uom(category_id);
CREATE INDEX IF NOT EXISTS idx_product_uom_name ON product_uom(name);

-- Products Table
CREATE TABLE IF NOT EXISTS product_product (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    list_price NUMERIC(10, 2) DEFAULT 0.0,
    standard_price NUMERIC(10, 2) DEFAULT 0.0,
    categ_id INTEGER REFERENCES product_category(id) ON DELETE SET NULL,
    type VARCHAR(50) DEFAULT 'consu',
    sale_ok BOOLEAN DEFAULT TRUE,
    purchase_ok BOOLEAN DEFAULT TRUE,
    active BOOLEAN DEFAULT TRUE,
    barcode VARCHAR(255),
    default_code VARCHAR(255),
    uom_id INTEGER REFERENCES product_uom(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_product_product_category ON product_product(categ_id);
CREATE INDEX IF NOT EXISTS idx_product_product_name ON product_product(name);
CREATE INDEX IF NOT EXISTS idx_product_product_barcode ON product_product(barcode);
CREATE INDEX IF NOT EXISTS idx_product_product_default_code ON product_product(default_code);
CREATE INDEX IF NOT EXISTS idx_product_product_uom ON product_product(uom_id);
CREATE INDEX IF NOT EXISTS idx_product_product_active ON product_product(active);

-- Insert default Unit of Measure Category
INSERT INTO product_uom_categ (name) VALUES ('Unit') ON CONFLICT DO NOTHING;

-- Insert default Units of Measure
INSERT INTO product_uom (name, category_id, factor, uom_type, rounding, active)
SELECT 'Units', id, 1.0, 'reference', 1.0, TRUE
FROM product_uom_categ WHERE name = 'Unit'
ON CONFLICT DO NOTHING;

-- Insert default Product Category
INSERT INTO product_category (name, active) VALUES ('All', TRUE) ON CONFLICT DO NOTHING;

