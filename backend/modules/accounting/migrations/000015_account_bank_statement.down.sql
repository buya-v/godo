-- Revert the bank statement model surface: drop the line first so its foreign
-- key to the statement cannot block the drop.
DROP TABLE IF EXISTS account_bank_statement_line;
DROP TABLE IF EXISTS account_bank_statement;
