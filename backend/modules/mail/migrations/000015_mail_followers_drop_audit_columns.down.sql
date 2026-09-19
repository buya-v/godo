-- Reverses 000015_mail_followers_drop_audit_columns: re-adds the four audit
-- columns with the defaults and foreign keys 000001 created, and restores the
-- BEFORE UPDATE trigger that maintains write_date. Existing rows get NULL for
-- create_uid / write_uid and CURRENT_TIMESTAMP for the two dates, which is the
-- state the columns are in on this join-like model when nobody has written to
-- it.

ALTER TABLE mail_followers ADD COLUMN IF NOT EXISTS create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP;
ALTER TABLE mail_followers ADD COLUMN IF NOT EXISTS write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP;
ALTER TABLE mail_followers ADD COLUMN IF NOT EXISTS create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL;
ALTER TABLE mail_followers ADD COLUMN IF NOT EXISTS write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL;

DROP TRIGGER IF EXISTS trigger_mail_followers_write_date ON mail_followers;
CREATE TRIGGER trigger_mail_followers_write_date
    BEFORE UPDATE ON mail_followers
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();
