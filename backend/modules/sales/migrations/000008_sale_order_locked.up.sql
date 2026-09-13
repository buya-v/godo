-- APP-SALE-001: core sale's sale.order carries a stored `locked` boolean
-- (default False). The reference's action_lock/action_unlock write it, and
-- action_cancel refuses a locked order with a UserError before it decides
-- whether to show the cancel wizard. godo had no column at all, so the guard
-- could not be modelled.
--
-- Odoo declares the column nullable with no server default and treats NULL as
-- False; godo's other booleans (for example product.is_storable) default to
-- FALSE, which reads back the same and keeps godo's readers unambiguous.
ALTER TABLE sale_order ADD COLUMN IF NOT EXISTS locked BOOLEAN DEFAULT FALSE;
