-- The reference's return flow goes through a transient `stock.return.picking`
-- wizard: on create it fills `product_return_moves` from the done picking's
-- moves, the user sets the quantities to return, and `action_create_returns`
-- builds and confirms a new picking that moves the goods back.
--
-- godo had no wizard, no return link between the two pickings, and no
-- return-picking-type link. Without these an operator cannot return a done
-- delivery to stock.

-- The type a picking returns to (outgoing -> incoming, incoming -> outgoing).
ALTER TABLE stock_picking_type ADD COLUMN IF NOT EXISTS return_picking_type_id INTEGER
    REFERENCES stock_picking_type(id) ON DELETE SET NULL;

-- The done picking a return was created from.
ALTER TABLE stock_picking ADD COLUMN IF NOT EXISTS return_id INTEGER
    REFERENCES stock_picking(id) ON DELETE SET NULL;

-- The move a return move reverses.
ALTER TABLE stock_move ADD COLUMN IF NOT EXISTS origin_returned_move_id INTEGER
    REFERENCES stock_move(id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS stock_return_picking (
    id SERIAL PRIMARY KEY,
    picking_id INTEGER REFERENCES stock_picking(id) ON DELETE CASCADE,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS stock_return_picking_line (
    id SERIAL PRIMARY KEY,
    wizard_id INTEGER REFERENCES stock_return_picking(id) ON DELETE CASCADE,
    product_id INTEGER REFERENCES product_product(id) ON DELETE SET NULL,
    move_id INTEGER REFERENCES stock_move(id) ON DELETE SET NULL,
    quantity DOUBLE PRECISION DEFAULT 0,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_stock_return_picking_line_wizard
    ON stock_return_picking_line(wizard_id);
CREATE INDEX IF NOT EXISTS idx_stock_picking_return ON stock_picking(return_id);

-- Wire the existing default types to each other the way the reference does:
-- a delivery returns to the receipt type, a receipt returns to the delivery
-- type. Matches on code so it is idempotent.
UPDATE stock_picking_type
SET return_picking_type_id = (SELECT id FROM stock_picking_type WHERE code = 'incoming' ORDER BY id LIMIT 1)
WHERE code = 'outgoing' AND return_picking_type_id IS NULL;

UPDATE stock_picking_type
SET return_picking_type_id = (SELECT id FROM stock_picking_type WHERE code = 'outgoing' ORDER BY id LIMIT 1)
WHERE code = 'incoming' AND return_picking_type_id IS NULL;
