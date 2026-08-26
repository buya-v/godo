-- Sequence table for generating sequential numbers
CREATE TABLE IF NOT EXISTS ir_sequence (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(255) NOT NULL,
    prefix VARCHAR(64) DEFAULT '',
    suffix VARCHAR(64) DEFAULT '',
    padding INTEGER DEFAULT 5,
    number_next INTEGER DEFAULT 1,
    number_increment INTEGER DEFAULT 1,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    use_date_range BOOLEAN DEFAULT FALSE,
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Drop legacy single-column unique constraints if they exist
ALTER TABLE ir_sequence DROP CONSTRAINT IF EXISTS ir_sequence_code_key;
ALTER TABLE ir_sequence DROP CONSTRAINT IF EXISTS ir_sequence_name_key;

-- Unique constraint: code + company (or null company for global sequences)
CREATE UNIQUE INDEX IF NOT EXISTS idx_ir_sequence_code_company ON ir_sequence(code, COALESCE(company_id, 0));

-- Index for efficient lookups
CREATE INDEX IF NOT EXISTS idx_ir_sequence_code ON ir_sequence(code);
CREATE INDEX IF NOT EXISTS idx_ir_sequence_active ON ir_sequence(active) WHERE active = TRUE;

COMMENT ON TABLE ir_sequence IS 'Number sequences for documents';
COMMENT ON COLUMN ir_sequence.code IS 'Unique code to identify sequence (e.g., sale.order)';
COMMENT ON COLUMN ir_sequence.prefix IS 'Prefix before number (e.g., SO, INV)';
COMMENT ON COLUMN ir_sequence.suffix IS 'Suffix after number';
COMMENT ON COLUMN ir_sequence.padding IS 'Number of digits to pad (e.g., 5 = 00001)';
COMMENT ON COLUMN ir_sequence.number_next IS 'Next number to use';
COMMENT ON COLUMN ir_sequence.number_increment IS 'Increment value between numbers';
COMMENT ON COLUMN ir_sequence.use_date_range IS 'Reset sequence per date range';

-- Insert default sequences
INSERT INTO ir_sequence (name, code, prefix, suffix, padding, number_next, number_increment, active) VALUES
    ('Sale Order', 'sale.order', 'SO', '', 5, 1, 1, TRUE),
    ('Purchase Order', 'purchase.order', 'PO', '', 5, 1, 1, TRUE),
    ('Invoice', 'account.invoice', 'INV', '', 5, 1, 1, TRUE),
    ('Bill', 'account.bill', 'BILL', '', 5, 1, 1, TRUE),
    ('Delivery Order', 'stock.picking.out', 'OUT', '', 5, 1, 1, TRUE),
    ('Receipt', 'stock.picking.in', 'IN', '', 5, 1, 1, TRUE),
    ('Product Reference', 'product.product', 'PROD', '', 5, 1, 1, TRUE),
    ('Partner Reference', 'res.partner', 'PART', '', 5, 1, 1, TRUE)
ON CONFLICT DO NOTHING;
