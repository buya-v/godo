-- Revert the account.incoterms model surface (APP-ACC-001f). Remove the
-- reference's xmlids this migration seeded, then the table.
DELETE FROM ir_model_data
WHERE module = 'account'
  AND model = 'account.incoterms'
  AND name LIKE 'incoterm\_%';
DROP TABLE IF EXISTS account_incoterms;
