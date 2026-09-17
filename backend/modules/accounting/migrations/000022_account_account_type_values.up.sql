-- account.account.internal_type: replace godo's invented four-value vocabulary
-- with the reference's account_type vocabulary (APP-ACC-001q).
--
-- The reference's account.account.account_type is a selection of eighteen
-- values read from godo_ref_apps fields_get. godo's internal_type held four
-- spellings that appear nowhere in that list -- current_assets, receivable,
-- payable, liquidity -- which only the four seeded chart accounts and the
-- payment/invoice lookup paths used. The registry declaration now carries the
-- reference's eighteen values, so every stored row must be moved onto the
-- reference's own name before selection validation rejects the old ones.
--
-- Mapping measured against the reference's seeded accounts, not assumed:
--   101403 Outstanding Receipts  current_assets -> asset_current
--   101404 Outstanding Payments  current_assets -> asset_current
--   121000 Account Receivable    receivable     -> asset_receivable
--   211000 Account Payable       payable        -> liability_payable
--   101401 Bank                  liquidity      -> asset_cash
--
-- Rows left NULL stay NULL: godo has no way to know what type the reference
-- would assign an account it did not seed. Idempotent: re-running leaves rows
-- already on the new values untouched.
UPDATE account_account
SET internal_type = CASE internal_type
        WHEN 'current_assets' THEN 'asset_current'
        WHEN 'receivable'     THEN 'asset_receivable'
        WHEN 'payable'        THEN 'liability_payable'
        WHEN 'liquidity'      THEN 'asset_cash'
        ELSE internal_type
    END
WHERE internal_type IN ('current_assets', 'receivable', 'payable', 'liquidity');
