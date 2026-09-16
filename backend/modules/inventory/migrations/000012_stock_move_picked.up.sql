-- stock.move.picked ("Picked") is the Odoo 18 boolean that button_validate
-- reads when it decides which moves complete and which are carried to a
-- backorder. Before this column godo inferred that decision from quantities
-- alone. A fresh move defaults false; button_validate's _pre_action_done_hook
-- sets it on a transfer's moves when the transfer has a nonzero quantity and
-- none of its moves is picked.
ALTER TABLE stock_move ADD COLUMN IF NOT EXISTS picked BOOLEAN NOT NULL DEFAULT FALSE;
