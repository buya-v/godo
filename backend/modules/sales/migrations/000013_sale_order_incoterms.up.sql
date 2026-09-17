-- APP-ACC-001g: wire account.incoterms into the sales order.
--
-- The pinned reference carries an order's Incoterms selection and the named
-- place it applies to on sale.order: incoterm (many2one account.incoterms,
-- string "Incoterm", stored) and incoterm_location (char, "Incoterm Location",
-- stored). godo registered no such fields, so an order could not carry an
-- incoterm.
--
-- This adds the two stored columns only. Defaulting an incoterm from the
-- company (the reference's stored res.company.incoterm_id, surfaced through a
-- related res.config.settings.incoterm_id) and propagating one onto the order's
-- invoice are NOT implemented here and remain open.
--
-- The many2one field is named incoterm (the reference's field name) but godo's
-- ORM stores a many2one in "<field>_id", so the column is incoterm_id. The
-- field name served over fields_get/read stays incoterm.
--
-- An earlier revision of this migration created the column as incoterm, so a
-- database upgraded from it is repaired in place: rename when the legacy
-- column is present and the correct one is not.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema()
                 AND table_name = 'sale_order' AND column_name = 'incoterm')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
                       WHERE table_schema = current_schema()
                         AND table_name = 'sale_order' AND column_name = 'incoterm_id') THEN
        ALTER TABLE sale_order RENAME COLUMN incoterm TO incoterm_id;
    END IF;
END $$;

ALTER TABLE sale_order ADD COLUMN IF NOT EXISTS incoterm_id INTEGER;
ALTER TABLE sale_order ADD COLUMN IF NOT EXISTS incoterm_location VARCHAR(255);

-- sales depends on accounting, whose 000018 creates account_incoterms, so the
-- foreign key resolves on a fresh install and on an upgrade. to_regclass
-- honours the search_path, unlike a hardcoded information_schema schema name.
DO $$
BEGIN
    IF to_regclass('account_incoterms') IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM pg_constraint c
                       JOIN pg_class t ON t.oid = c.conrelid
                       JOIN pg_namespace n ON n.oid = t.relnamespace
                       WHERE c.conname = 'sale_order_incoterm_id_fkey'
                         AND n.nspname = current_schema()) THEN
        ALTER TABLE sale_order ADD CONSTRAINT sale_order_incoterm_id_fkey
            FOREIGN KEY (incoterm_id) REFERENCES account_incoterms(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_sale_order_incoterm ON sale_order(incoterm_id);

COMMENT ON COLUMN sale_order.incoterm_id IS 'Incoterm (sale.order.incoterm)';
COMMENT ON COLUMN sale_order.incoterm_location IS 'Incoterm Location (sale.order.incoterm_location)';
