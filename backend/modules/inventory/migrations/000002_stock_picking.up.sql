-- stock.picking and stock.picking.type: godo modelled stock moves but had
-- nothing to group them into a transfer, which is the document a warehouse
-- actually works from. stock_move carried a free-text `reference` column
-- instead of a link to one.
--
-- Both models are needed together: the reference makes picking_type_id
-- required on a picking, and a picking without a type has no code (incoming /
-- outgoing / internal) and so no meaning.

CREATE TABLE IF NOT EXISTS stock_picking_type (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(16) NOT NULL,
    sequence_code VARCHAR(16) NOT NULL,
    sequence INTEGER DEFAULT 10,
    warehouse_id INTEGER REFERENCES stock_warehouse(id) ON DELETE CASCADE,
    default_location_src_id INTEGER REFERENCES stock_location(id) ON DELETE SET NULL,
    default_location_dest_id INTEGER REFERENCES stock_location(id) ON DELETE SET NULL,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    CONSTRAINT stock_picking_type_code_check CHECK (code IN ('incoming', 'outgoing', 'internal'))
);

CREATE TABLE IF NOT EXISTS stock_picking (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    origin VARCHAR(255),
    note TEXT,
    state VARCHAR(16) DEFAULT 'draft',
    priority VARCHAR(1) DEFAULT '0',
    picking_type_id INTEGER NOT NULL REFERENCES stock_picking_type(id) ON DELETE RESTRICT,
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    location_id INTEGER NOT NULL REFERENCES stock_location(id) ON DELETE RESTRICT,
    location_dest_id INTEGER NOT NULL REFERENCES stock_location(id) ON DELETE RESTRICT,
    -- A picking may be split, leaving the remainder in a backorder that points
    -- back at the transfer it came from.
    backorder_id INTEGER REFERENCES stock_picking(id) ON DELETE SET NULL,
    user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    scheduled_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    date_deadline TIMESTAMP,
    date_done TIMESTAMP,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    CONSTRAINT stock_picking_state_check
        CHECK (state IN ('draft', 'waiting', 'confirmed', 'assigned', 'done', 'cancel')),
    CONSTRAINT stock_picking_priority_check CHECK (priority IN ('0', '1'))
);

-- move_ids on the picking is the inverse of this column.
ALTER TABLE stock_move ADD COLUMN IF NOT EXISTS picking_id INTEGER
    REFERENCES stock_picking(id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_stock_picking_state ON stock_picking(state);
CREATE INDEX IF NOT EXISTS idx_stock_picking_picking_type ON stock_picking(picking_type_id);
CREATE INDEX IF NOT EXISTS idx_stock_picking_partner ON stock_picking(partner_id);
CREATE INDEX IF NOT EXISTS idx_stock_move_picking ON stock_move(picking_id);

-- Two picking types matching the reference's own defaults, wired to the
-- warehouse's stock location where one exists. Without a type no picking can be
-- created at all, so a usable install needs at least these.
INSERT INTO stock_picking_type (name, code, sequence_code, sequence, default_location_dest_id, default_location_src_id)
SELECT 'Receipts', 'incoming', 'IN', 10,
       (SELECT id FROM stock_location WHERE usage = 'internal' ORDER BY id LIMIT 1),
       NULL
WHERE NOT EXISTS (SELECT 1 FROM stock_picking_type WHERE code = 'incoming');

INSERT INTO stock_picking_type (name, code, sequence_code, sequence, default_location_src_id, default_location_dest_id)
SELECT 'Delivery Orders', 'outgoing', 'OUT', 20,
       (SELECT id FROM stock_location WHERE usage = 'internal' ORDER BY id LIMIT 1),
       NULL
WHERE NOT EXISTS (SELECT 1 FROM stock_picking_type WHERE code = 'outgoing');
