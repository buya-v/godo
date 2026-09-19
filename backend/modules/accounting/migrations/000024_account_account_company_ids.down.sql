-- Reverses 000024: account.account.company_ids goes back to the scalar
-- company_id and the junction table is dropped.
--
-- The up migration is lossless in the forward direction. The reverse cannot be
-- for a shared account: it may name several companies, which a single integer
-- cannot hold, so this migration RAISEs rather than collapsing the set and
-- discarding the extra companies -- the same refuse-rather-than-lose rule the
-- up direction applies to company_id. When every account names at most one
-- company the reverse is exact; if the junction is empty the column stays NULL.

ALTER TABLE account_account
    ADD COLUMN IF NOT EXISTS company_id integer REFERENCES res_company(id) ON DELETE SET NULL;

DO $$
DECLARE
    shared integer := 0;
BEGIN
    IF to_regclass('account_account_res_company_rel') IS NOT NULL THEN
        SELECT count(*) INTO shared FROM (
            SELECT account_account_id
            FROM account_account_res_company_rel
            GROUP BY account_account_id
            HAVING count(*) > 1
        ) multi;
        IF shared > 0 THEN
            RAISE EXCEPTION 'APP-ACC-001u down: % account_account row(s) name more than one company; refusing to collapse company_ids into a single company_id', shared;
        END IF;
        UPDATE account_account a
        SET company_id = (SELECT min(r.res_company_id)
                          FROM account_account_res_company_rel r
                          WHERE r.account_account_id = a.id);
    END IF;
END $$;

DROP TABLE IF EXISTS account_account_res_company_rel;

-- Restore the arches the up migration rewrote to name company_id again.
UPDATE ir_ui_view
SET arch = replace(arch, '<field name="company_ids" optional="hide"/>', '<field name="company_id" optional="hide"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.account' AND type = 'list' AND name = 'account.account.list'
  AND position('<field name="company_ids"' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch, '<field name="company_ids"/>', '<field name="company_id"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.account' AND type = 'form' AND name = 'account.account.form'
  AND position('<field name="company_ids"' in arch) > 0;
