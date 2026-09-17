-- APP-ACC-001g: wire account.incoterms into invoicing.
--
-- The pinned reference carries an invoice's Incoterms selection and the named
-- place it applies to on account.move: invoice_incoterm_id (many2one
-- account.incoterms, string "Incoterm", stored) and incoterm_location (char,
-- "Incoterm Location", stored). godo registered account.incoterms in 000018 but
-- stored neither pointer, so an invoice could not carry an incoterm.
--
-- This adds the two stored columns only. Defaulting an incoterm (the reference
-- exposes a stored res.company.incoterm_id and a related, non-stored
-- res.config.settings.incoterm_id) and propagating one from a sale order to its
-- invoice are NOT implemented here and remain open.
ALTER TABLE account_move ADD COLUMN IF NOT EXISTS invoice_incoterm_id INTEGER;
ALTER TABLE account_move ADD COLUMN IF NOT EXISTS incoterm_location VARCHAR(255);

-- 000018 in this module creates account_incoterms, so the foreign key resolves
-- on a fresh install (000018 runs first) and on an upgrade. to_regclass honours
-- the search_path, unlike a hardcoded information_schema.schema_name = 'public'.
DO $$
BEGIN
    IF to_regclass('account_incoterms') IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM pg_constraint c
                       JOIN pg_class t ON t.oid = c.conrelid
                       JOIN pg_namespace n ON n.oid = t.relnamespace
                       WHERE c.conname = 'account_move_invoice_incoterm_id_fkey'
                         AND n.nspname = current_schema()) THEN
        ALTER TABLE account_move ADD CONSTRAINT account_move_invoice_incoterm_id_fkey
            FOREIGN KEY (invoice_incoterm_id) REFERENCES account_incoterms(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_account_move_invoice_incoterm ON account_move(invoice_incoterm_id);

COMMENT ON COLUMN account_move.invoice_incoterm_id IS 'Incoterm (account.move.invoice_incoterm_id)';
COMMENT ON COLUMN account_move.incoterm_location IS 'Incoterm Location (account.move.incoterm_location)';
