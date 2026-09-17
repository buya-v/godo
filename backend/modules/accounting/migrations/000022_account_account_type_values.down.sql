-- Reverse 000022: put godo's four pre-APP-ACC-001q spellings back.
--
-- Every account that carries one of the new values while the old vocabulary
-- was in force could only have received it from this migration, because the
-- old registry accepted no selection at all and the old code paths wrote only
-- the four spellings, so the reverse is unambiguous on a godo database.
UPDATE account_account
SET internal_type = CASE internal_type
        WHEN 'asset_current'      THEN 'current_assets'
        WHEN 'asset_receivable'   THEN 'receivable'
        WHEN 'liability_payable'  THEN 'payable'
        WHEN 'asset_cash'         THEN 'liquidity'
        ELSE internal_type
    END
WHERE internal_type IN ('asset_current', 'asset_receivable', 'liability_payable', 'asset_cash');
