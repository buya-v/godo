-- Customer-invoice fields the reference carries on account.move and
-- account.move.line but godo's accounting foundation did not model.
--
-- sale.order's invoice step creates a draft out_invoice whose header records
-- the originating order (invoice_origin) and the untaxed/tax split
-- (amount_untaxed, amount_tax), and whose product lines carry the invoice
-- quantity and price (product_id, quantity, price_unit) plus a display_type
-- that separates product lines from section/note/payment-term lines.
--
-- account.move.line.product_id points at product_product, but accounting does
-- not depend on product: the column is created unconditionally and the foreign
-- key is added only when product_product exists (the same guarded pattern as
-- sales 000003 for crm_lead), so a fresh database where accounting is installed
-- before product still gets the plain INTEGER column.
ALTER TABLE account_move ADD COLUMN IF NOT EXISTS invoice_origin VARCHAR(255);
ALTER TABLE account_move ADD COLUMN IF NOT EXISTS amount_untaxed NUMERIC(15, 2) DEFAULT 0.0;
ALTER TABLE account_move ADD COLUMN IF NOT EXISTS amount_tax NUMERIC(15, 2) DEFAULT 0.0;

ALTER TABLE account_move_line ADD COLUMN IF NOT EXISTS product_id INTEGER;
ALTER TABLE account_move_line ADD COLUMN IF NOT EXISTS quantity NUMERIC(15, 4) DEFAULT 0.0;
ALTER TABLE account_move_line ADD COLUMN IF NOT EXISTS price_unit NUMERIC(15, 4) DEFAULT 0.0;
ALTER TABLE account_move_line ADD COLUMN IF NOT EXISTS display_type VARCHAR(50);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_schema = 'public' AND table_name = 'product_product')
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'account_move_line_product_id_fkey') THEN
        ALTER TABLE account_move_line ADD CONSTRAINT account_move_line_product_id_fkey
            FOREIGN KEY (product_id) REFERENCES product_product(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_account_move_line_product ON account_move_line(product_id);
