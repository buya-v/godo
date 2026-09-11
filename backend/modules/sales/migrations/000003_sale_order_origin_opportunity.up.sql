-- Core sale's sale.order.origin ("Source Document") and sale_crm's
-- sale.order.opportunity_id (many2one crm.lead) record where a quotation came
-- from. sale_crm adds opportunity_id because it depends on crm, but godo's
-- sales module does not, so the column is created here and the crm_lead foreign
-- key is added only when crm_lead is present -- the same guarded pattern as
-- crm's 000002_utm_foreign_keys. On a fresh database where sales is installed
-- before crm the constraint is skipped and the column stays a plain INTEGER,
-- which behaves identically.
ALTER TABLE sale_order ADD COLUMN IF NOT EXISTS origin VARCHAR(255);
ALTER TABLE sale_order ADD COLUMN IF NOT EXISTS opportunity_id INTEGER;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_schema = 'public' AND table_name = 'crm_lead')
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sale_order_opportunity_id_fkey') THEN
        ALTER TABLE sale_order ADD CONSTRAINT sale_order_opportunity_id_fkey
            FOREIGN KEY (opportunity_id) REFERENCES crm_lead(id) ON DELETE SET NULL;
    END IF;
END $$;
