-- APP-ACC-001h: res.company.incoterm_id, the company-level default Incoterm.
--
-- The pinned Odoo 18 reference stores res.company.incoterm_id (many2one
-- account.incoterms, string "Default incoterm", store=true, required=false)
-- and exposes it to its settings form as a related, non-stored
-- res.config.settings.incoterm_id. godo's res_company had no incoterm column
-- and the Go registry declared no such field, so a company could not carry the
-- default an outbound invoice inherits.
--
-- The column and the index only. account.incoterms is created by the
-- accounting module (000018), which base does not depend on, so the foreign
-- key is added only when that table is already present; on a fresh base-only
-- install the column stays a plain integer, exactly as the reference's FK
-- resolves only once account is installed.
ALTER TABLE res_company ADD COLUMN IF NOT EXISTS incoterm_id INTEGER;

DO $$
BEGIN
    IF to_regclass('account_incoterms') IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM pg_constraint c
                       JOIN pg_class t ON t.oid = c.conrelid
                       JOIN pg_namespace n ON n.oid = t.relnamespace
                       WHERE c.conname = 'res_company_incoterm_id_fkey'
                         AND n.nspname = current_schema()) THEN
        ALTER TABLE res_company ADD CONSTRAINT res_company_incoterm_id_fkey
            FOREIGN KEY (incoterm_id) REFERENCES account_incoterms(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_res_company_incoterm ON res_company(incoterm_id);

COMMENT ON COLUMN res_company.incoterm_id IS 'Default incoterm (res.company.incoterm_id)';
