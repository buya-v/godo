-- TECH-004c: the invoice line amount fields the reference stores on
-- account.move.line. The reference declares discount (float, "Discount (%)"),
-- price_subtotal and price_total (stored, readonly, monetary); godo modelled
-- none of them, so no invoice report could show a per-line amount. godo has no
-- account.tax model, so a line is tax-free and price_total equals
-- price_subtotal. This migration only adds the columns; the stored computes
-- that fill them live in models.go.
ALTER TABLE account_move_line ADD COLUMN IF NOT EXISTS discount DOUBLE PRECISION DEFAULT 0.0;
ALTER TABLE account_move_line ADD COLUMN IF NOT EXISTS price_subtotal NUMERIC(15, 2) DEFAULT 0.0;
ALTER TABLE account_move_line ADD COLUMN IF NOT EXISTS price_total NUMERIC(15, 2) DEFAULT 0.0;
