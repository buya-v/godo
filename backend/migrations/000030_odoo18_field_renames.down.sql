DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'stock_move' AND column_name = 'quantity') THEN
        ALTER TABLE stock_move RENAME COLUMN quantity TO quantity_done;
    END IF;
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'res_company' AND column_name = 'company_registry') THEN
        ALTER TABLE res_company RENAME COLUMN company_registry TO registration_number;
    END IF;
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'res_company' AND column_name = 'vat') THEN
        ALTER TABLE res_company RENAME COLUMN vat TO tax_id;
    END IF;
END $$;
