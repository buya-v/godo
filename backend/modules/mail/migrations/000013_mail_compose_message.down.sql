-- MAIL-002j: drop the mail.compose.message wizard, its junctions and the
-- base.group_user access row the up migration added.
DROP TABLE IF EXISTS mail_compose_message_ir_attachments_rel;
DROP TABLE IF EXISTS mail_compose_message_res_partner_rel;
DROP TABLE IF EXISTS mail_compose_message;

DELETE FROM ir_model_access
 WHERE name = 'mail.compose.message.user'
   AND NOT EXISTS (SELECT 1 FROM mail_compose_message);
