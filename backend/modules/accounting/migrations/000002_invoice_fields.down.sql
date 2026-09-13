ALTER TABLE account_move_line DROP CONSTRAINT IF EXISTS account_move_line_product_id_fkey;
DROP INDEX IF EXISTS idx_account_move_line_product;
ALTER TABLE account_move_line DROP COLUMN IF EXISTS display_type;
ALTER TABLE account_move_line DROP COLUMN IF EXISTS price_unit;
ALTER TABLE account_move_line DROP COLUMN IF EXISTS quantity;
ALTER TABLE account_move_line DROP COLUMN IF EXISTS product_id;

ALTER TABLE account_move DROP COLUMN IF EXISTS amount_tax;
ALTER TABLE account_move DROP COLUMN IF EXISTS amount_untaxed;
ALTER TABLE account_move DROP COLUMN IF EXISTS invoice_origin;
