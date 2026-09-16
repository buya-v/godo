-- Reverses 000008: drops the MAIL-002f column comments. No data and no column
-- type were changed, so nothing else needs restoring.
COMMENT ON COLUMN mail_activity.res_id IS NULL;
COMMENT ON COLUMN mail_activity_type.res_model IS NULL;
