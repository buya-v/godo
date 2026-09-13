-- stock_account adds `to_refund` ("Update quantities on SO/PO") to stock.move
-- and to the return wizard's stock.return.picking.line. qty_delivered reads it:
-- a done return move subtracts from the delivered quantity only when to_refund
-- is set, otherwise the goods came back to stock without adjusting the order.
-- Before this column godo treated every return as a refund.
--
-- The wizard line defaults true (the reference's StockReturnPickingLine sets
-- `default=True`); a plain move defaults false, so existing delivery and
-- non-return moves keep adding to qty_delivered.
ALTER TABLE stock_move ADD COLUMN IF NOT EXISTS to_refund BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE stock_return_picking_line ADD COLUMN IF NOT EXISTS to_refund BOOLEAN NOT NULL DEFAULT TRUE;
