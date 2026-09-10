-- Align field names with the pinned Odoo 18 reference.
--
-- godo was written to Odoo 15/16 conventions; a differential survey against the
-- pin (4cadc97d) measured fourteen renames. This migration takes the first
-- unambiguous batch. Each rename is guarded, so it is safe on a fresh database
-- where the module migrations already create the new name, and on an existing
-- one where the old name is present.
--
-- Deliberately NOT included here:
--   * coop.cooperative.registration_number -- a godo-only model with no Odoo
--     counterpart, so its naming is godo's own and must not follow the reference.
--   * account.account.user_type_id -> account_type -- not a rename. godo models
--     it as a many2one to the godo-only account.account.type, while the
--     reference makes account_type a selection. Changing that is a type change
--     and needs its own migration.

DO $$
BEGIN
    -- stock.move: renamed in Odoo 17.
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'stock_move' AND column_name = 'quantity_done')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'stock_move' AND column_name = 'quantity') THEN
        ALTER TABLE stock_move RENAME COLUMN quantity_done TO quantity;
    END IF;

    -- res.company: the reference calls these company_registry and vat.
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'res_company' AND column_name = 'registration_number')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'res_company' AND column_name = 'company_registry') THEN
        ALTER TABLE res_company RENAME COLUMN registration_number TO company_registry;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'res_company' AND column_name = 'tax_id')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'res_company' AND column_name = 'vat') THEN
        ALTER TABLE res_company RENAME COLUMN tax_id TO vat;
    END IF;
END $$;
