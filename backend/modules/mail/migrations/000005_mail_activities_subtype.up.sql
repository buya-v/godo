-- MAIL-002a: the Activities message subtype (mail.mt_activities).
--
-- Completing an activity posts a message on the record ("<type> done", the
-- activity note and the user's feedback). The reference posts that message with
-- subtype_xmlid='mail.mt_activities' (addons/mail/models/mail_activity.py
-- `_action_done`). godo seeded only mail.mt_comment and mail.mt_note, so the
-- message carried no subtype. The reference defines mt_activities as
-- internal=true, default=false, sequence=90, so it is not one of the
-- non-internal subtypes a new follower subscribes to (MAIL-001e).
INSERT INTO mail_message_subtype (name, description, internal, "default", sequence)
SELECT 'Activities', NULL, true, false, 90
WHERE NOT EXISTS (SELECT 1 FROM mail_message_subtype WHERE name = 'Activities');

INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'mail', 'mt_activities', 'mail.message.subtype', id
FROM mail_message_subtype
WHERE name = 'Activities'
ON CONFLICT (module, name) DO UPDATE SET res_id = EXCLUDED.res_id;
