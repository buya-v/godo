-- Revert the account.payment.method dictionary: its ir_model_data rows first,
-- then the table.
DELETE FROM ir_model_data
WHERE module = 'account'
  AND name IN ('account_payment_method_manual_in', 'account_payment_method_manual_out')
  AND model = 'account.payment.method';

DROP TABLE IF EXISTS account_payment_method;
