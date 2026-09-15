-- Mail Module Tables Rollback

-- Drop tables in reverse dependency order
DROP TABLE IF EXISTS mail_followers CASCADE;
DROP TABLE IF EXISTS mail_message CASCADE;
DROP TABLE IF EXISTS mail_message_subtype CASCADE;

-- Drop triggers (already handled by CASCADE, but for completeness)
DROP TRIGGER IF EXISTS trigger_mail_followers_write_date ON mail_followers;
DROP TRIGGER IF EXISTS trigger_mail_message_write_date ON mail_message;
DROP TRIGGER IF EXISTS trigger_mail_message_subtype_write_date ON mail_message_subtype;

-- Remove the subtype xmlids the up migration seeded
DELETE FROM ir_model_data
WHERE module = 'mail' AND name IN ('mt_comment', 'mt_note');

-- Note: We don't drop the update_write_date_column() function as it may be used by other modules
