-- Revert the account.payment slice: drop the payment table and remove exactly
-- the module data 000004 seeded (journal BNK1, the outstanding receipts /
-- payments accounts, the receivable / payable accounts, the bank account and
-- the payment sequence), matched by code and name so a pre-existing chart is
-- left alone.
DROP TABLE IF EXISTS account_payment;

DO $$
BEGIN
    IF to_regclass('ir_sequence') IS NOT NULL THEN
        DELETE FROM ir_sequence WHERE code = 'account.payment.bank';
    END IF;

    DELETE FROM account_journal WHERE code = 'BNK1' AND name = 'Bank';

    DELETE FROM account_account
    WHERE (code = '101403' AND name = 'Outstanding Receipts')
       OR (code = '101404' AND name = 'Outstanding Payments')
       OR (code = '121000' AND name = 'Account Receivable')
       OR (code = '211000' AND name = 'Account Payable')
       OR (code = '101401' AND name = 'Bank');
END $$;
