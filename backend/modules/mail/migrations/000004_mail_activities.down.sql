-- Reverses 000004: removes the mail activity tables, their seeded xmlids and
-- the base.group_user access rows.
DELETE FROM ir_model_access WHERE name IN ('mail.activity.user', 'mail.activity.type.user');

DELETE FROM ir_model_data WHERE module = 'mail' AND name IN (
    'mail_activity_data_email',
    'mail_activity_data_call',
    'mail_activity_data_meeting',
    'mail_activity_data_todo',
    'mail_activity_data_upload_document',
    'mail_activity_data_warning'
);

DROP TRIGGER IF EXISTS trigger_mail_activity_write_date ON mail_activity;
DROP TABLE IF EXISTS mail_activity;

DROP TRIGGER IF EXISTS trigger_mail_activity_type_write_date ON mail_activity_type;
DROP TABLE IF EXISTS mail_activity_type;
