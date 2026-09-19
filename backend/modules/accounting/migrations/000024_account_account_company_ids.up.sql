-- APP-ACC-001u: account.account's scalar company_id becomes the pinned Odoo 18
-- reference's company_ids many2many.
--
-- Measured against the pinned reference (godo_ref_apps, fields_get of
-- account.account and information_schema): company_id is ABSENT, company_ids is
-- a many2many to res.company with string 'Companies', and its junction table is
-- account_account_res_company_rel with columns account_account_id and
-- res_company_id, PRIMARY KEY (account_account_id, res_company_id), an index on
-- (res_company_id, account_account_id) and both foreign keys ON DELETE CASCADE.
-- Odoo made accounts shareable across companies in 17, which is why the scalar
-- became a set, so the two are not equivalent and the data must move.
--
-- Real data: measured on this run's isolated dev database (godo_oh) before the
-- migration, account_account holds 16 rows and 5 of them carry a non-null
-- company_id. Every one of those values is copied into the junction below, and
-- the migration RAISEs rather than dropping company_id if any non-null value
-- did not reach the junction -- the pattern module base migration 000012 used
-- for res.partner.country. Only account.account changes: account.tax,
-- account.journal, account.move, account.move.line and account.payment keep the
-- company_id the reference genuinely declares on those models.
--
-- Idempotent: the junction is created with IF NOT EXISTS, the copy is
-- ON CONFLICT DO NOTHING and the drop is IF EXISTS, so a fresh database (where
-- the module views seed company_ids directly) and an upgraded one reach the
-- same state.

CREATE TABLE IF NOT EXISTS account_account_res_company_rel (
    account_account_id integer NOT NULL REFERENCES account_account(id) ON DELETE CASCADE,
    res_company_id integer NOT NULL REFERENCES res_company(id) ON DELETE CASCADE,
    PRIMARY KEY (account_account_id, res_company_id)
);

-- The reference's own index name (read from godo_ref_apps pg_indexes).
CREATE INDEX IF NOT EXISTS account_account_res_company_r_res_company_id_account_accoun_idx
    ON account_account_res_company_rel (res_company_id, account_account_id);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema()
                 AND table_name = 'account_account'
                 AND column_name = 'company_id') THEN
        INSERT INTO account_account_res_company_rel (account_account_id, res_company_id)
        SELECT id, company_id FROM account_account WHERE company_id IS NOT NULL
        ON CONFLICT DO NOTHING;
    END IF;
END $$;

-- Refuse to drop company_id while any non-null value is missing from the
-- junction, rather than discarding an account's company silently.
DO $$
DECLARE
    unmigrated integer := 0;
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema()
                 AND table_name = 'account_account'
                 AND column_name = 'company_id') THEN
        SELECT count(*) INTO unmigrated
        FROM account_account a
        WHERE a.company_id IS NOT NULL
          AND NOT EXISTS (SELECT 1 FROM account_account_res_company_rel r
                          WHERE r.account_account_id = a.id
                            AND r.res_company_id = a.company_id);
    END IF;
    IF unmigrated > 0 THEN
        RAISE EXCEPTION 'APP-ACC-001u: % account_account row(s) carry a company_id that did not reach account_account_res_company_rel; refusing to drop account_account.company_id', unmigrated;
    END IF;
END $$;

ALTER TABLE account_account DROP COLUMN IF EXISTS company_id;

-- The seeded list and form arches name the dropped column. Module data loading
-- seeds a view once and does not rewrite its arch, so the installed rows are
-- rewritten here, matching data/views.xml (000007 and 000023 set the precedent).
UPDATE ir_ui_view
SET arch = replace(arch, '<field name="company_id" optional="hide"/>', '<field name="company_ids" optional="hide"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.account' AND type = 'list' AND name = 'account.account.list'
  AND position('<field name="company_ids"' in arch) = 0
  AND position('<field name="company_id" optional="hide"/>' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch, '<field name="company_id"/>', '<field name="company_ids"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.account' AND type = 'form' AND name = 'account.account.form'
  AND position('<field name="company_ids"' in arch) = 0
  AND position('<field name="company_id"/>' in arch) > 0;
