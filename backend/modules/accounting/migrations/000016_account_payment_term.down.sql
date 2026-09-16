-- Revert the payment term model surface: drop the line first so its foreign
-- key to the term cannot block the drop.
DROP TABLE IF EXISTS account_payment_term_line;
DROP TABLE IF EXISTS account_payment_term;
