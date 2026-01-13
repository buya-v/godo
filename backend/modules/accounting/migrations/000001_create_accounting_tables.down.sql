-- Drop Accounting Module Tables

DROP TRIGGER IF EXISTS trigger_move_line_balance ON account_move_line;
DROP FUNCTION IF EXISTS calculate_move_line_balance();
DROP TABLE IF EXISTS account_move_line;
DROP TABLE IF EXISTS account_move;
DROP TABLE IF EXISTS account_journal;
DROP TABLE IF EXISTS account_account;
DROP TABLE IF EXISTS account_account_type;
