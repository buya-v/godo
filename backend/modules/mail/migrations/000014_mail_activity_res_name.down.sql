-- Reverses 000014: drops the MAIL-002l mail.activity.res_name column and its
-- comment. No other column, data or type was changed by the up migration.
COMMENT ON COLUMN mail_activity.res_name IS NULL;
ALTER TABLE mail_activity DROP COLUMN IF EXISTS res_name;
