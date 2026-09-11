-- Odoo's product.product inherits description_sale ("Sales Description") from
-- product.template and appends it to the line name in
-- get_product_multiline_description_sale. godo's product table had no such
-- column, so the sale.order.line name default could only replicate the
-- display-name half. Add it as plain text. Guarded so it is a no-op if the
-- column already exists (fresh installs define it here, existing databases add
-- it once).
ALTER TABLE product_product ADD COLUMN IF NOT EXISTS description_sale TEXT;
