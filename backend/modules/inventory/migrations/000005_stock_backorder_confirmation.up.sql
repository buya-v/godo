-- The reference's partially reserved transfer validation goes through a
-- transient `stock.backorder.confirmation` wizard: button_validate returns its
-- action instead of completing the transfer, and the wizard's `process` choice
-- completes the transfer with the reserved quantities and creates a backorder
-- transfer for the remainder.
--
-- godo had no wizard, so a partly reserved transfer could not be validated at
-- all. The reference wizard covers several pickings at once through a pick_ids
-- many2many and a per-line to_backorder flag; godo stores the single transfer
-- the slice needs in picking_id.
CREATE TABLE IF NOT EXISTS stock_backorder_confirmation (
    id SERIAL PRIMARY KEY,
    picking_id INTEGER REFERENCES stock_picking(id) ON DELETE CASCADE,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_stock_backorder_confirmation_picking
    ON stock_backorder_confirmation(picking_id);
