-- MAIL-001c: mail.notification, the recipient rows message_post creates.
--
-- The pinned reference creates one row per notified recipient of a posted
-- message (one per follower subscribed to the message's subtype, minus the
-- author). The table mirrors the columns godo stores; the reference's
-- mail_mail_id (outgoing e-mail), sms_*, letter and failure fields are out of
-- scope, and the reference stores no create/write audit columns on this model.
--
-- The reference's foreign keys are reproduced so a thread unlink deletes a
-- message's notifications and deleting a recipient partner does the same:
--   mail_message_id -> mail_message(id) ON DELETE CASCADE
--   res_partner_id  -> res_partner(id)  ON DELETE CASCADE
--   author_id       -> res_partner(id)  ON DELETE SET NULL
-- The reference's check constraint (an email/inbox notification needs a
-- recipient) is reproduced too.

CREATE TABLE IF NOT EXISTS mail_notification (
	id SERIAL PRIMARY KEY,
	res_partner_id INTEGER REFERENCES res_partner(id) ON DELETE CASCADE,
	notification_type VARCHAR(50) NOT NULL DEFAULT 'inbox',
	notification_status VARCHAR(50) DEFAULT 'ready',
	is_read BOOLEAN DEFAULT false,
	read_date TIMESTAMP WITH TIME ZONE,
	mail_message_id INTEGER NOT NULL REFERENCES mail_message(id) ON DELETE CASCADE,
	author_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
	CONSTRAINT mail_notification_notification_partner_required CHECK (
		notification_type NOT IN ('email', 'inbox') OR res_partner_id IS NOT NULL
	)
);

-- The reference's two indexes (mail_notification._auto_init).
CREATE INDEX IF NOT EXISTS mail_notification_res_partner_id_is_read_notification_status_mail_message_id
	ON mail_notification (res_partner_id, is_read, notification_status, mail_message_id);
CREATE INDEX IF NOT EXISTS mail_notification_author_id_notification_status_failure
	ON mail_notification (author_id, notification_status)
	WHERE notification_status IN ('bounce', 'exception');

INSERT INTO ir_model (model, name, state, create_date, write_date)
SELECT 'mail.notification', 'Message Notifications', 'manual', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM ir_model WHERE model = 'mail.notification');

-- The reference grants base.group_user read/write/create (no unlink) on
-- mail.notification (ir_model_access 'mail.notification' for Internal User).
INSERT INTO ir_model_access (
	name, model_id, group_id,
	perm_read, perm_write, perm_create, perm_unlink,
	active, create_date, write_date
)
SELECT 'mail.notification.user', m.id, g.id, true, true, true, false, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'mail.notification' AND g.name = 'Internal User'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'mail.notification.user');
