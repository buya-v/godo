-- MAIL-001c down migration: remove mail.notification, its access rows and the
-- ir_model record the up migration inserted.
DELETE FROM ir_model_access WHERE name = 'mail.notification.user';
DELETE FROM ir_model WHERE model = 'mail.notification';
DROP TABLE IF EXISTS mail_notification;
