-- MAIL-002j: mail.compose.message, the reference's composition wizard, in
-- comment mode (posting a note on a record).
--
-- Measured on the pinned Odoo 18 reference (godo_ref_apps) with fields_get,
-- \d mail_compose_message and a ZQ7 composer probe:
--
--   composition_mode selection "Composition mode", store true, not required,
--                    options comment -> "Post on a document",
--                            mass_mail -> "Email Mass Mailing"
--   template_id      many2one "Use template", relation mail.template, store true
--   body             html "Contents", store true
--   subject          char "Subject", store true
--   partner_ids      many2many "Additional Contacts", relation res.partner,
--                    store true, junction
--                    mail_compose_message_res_partner_rel(wizard_id, partner_id)
--   attachment_ids   many2many "Attachments", relation ir.attachment, store true,
--                    junction
--                    mail_compose_message_ir_attachments_rel(wizard_id, attachment_id)
--   model            char "Related Document Model", store true
--   res_ids          text "Related Document IDs", store true (the client sends
--                    default_res_ids as a list; the reference stores the list's
--                    Python repr -- measured "[24875]" for one id)
--   record_name      char "Record Name", store true
--   message_type     selection "Type", store true, NOT NULL: auto_comment ->
--                    "Automated Targeted Notification", comment -> "Comment",
--                    notification -> "System notification"
--   subtype_id       many2one "Subtype", relation mail.message.subtype
--   author_id        many2one "Author", relation res.partner
--
-- The reference's ir_model name for the model is "Email composition wizard",
-- which the registry description matches, and base.group_user carries
-- read + write + create (no unlink) on it.
--
-- Comment mode stores and posts the composed note. GATED, not built here: every
-- field the send / mass-mail / email composition mode depends on -- email_from,
-- email_to, reply_to, email_layout_xmlid, mail_server_id, scheduled_date,
-- template_name, auto_delete, auto_delete_keep_log, force_send,
-- use_exclusion_list, email_add_signature, reply_to_force_new, res_domain,
-- parent_id, lang, mail_activity_type_id, record_company_id,
-- res_domain_user_id, record_alias_domain_id -- is left out because delivery
-- depends on the outgoing-mail decision (mail.mail/MTA) that is still open.
-- Those fields are gated by that decision, not missing by omission.

CREATE TABLE IF NOT EXISTS mail_compose_message (
	id SERIAL PRIMARY KEY,
	template_id INTEGER REFERENCES mail_template(id) ON DELETE SET NULL,
	author_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
	subtype_id INTEGER REFERENCES mail_message_subtype(id) ON DELETE SET NULL,
	subject VARCHAR(255),
	composition_mode VARCHAR(255),
	model VARCHAR(255),
	record_name VARCHAR(255),
	message_type VARCHAR(255) NOT NULL,
	body TEXT,
	res_ids TEXT,
	create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS mail_compose_message_res_partner_rel (
	wizard_id INTEGER NOT NULL REFERENCES mail_compose_message(id) ON DELETE CASCADE,
	partner_id INTEGER NOT NULL REFERENCES res_partner(id) ON DELETE CASCADE,
	PRIMARY KEY (wizard_id, partner_id)
);

CREATE TABLE IF NOT EXISTS mail_compose_message_ir_attachments_rel (
	wizard_id INTEGER NOT NULL REFERENCES mail_compose_message(id) ON DELETE CASCADE,
	attachment_id INTEGER NOT NULL REFERENCES ir_attachment(id) ON DELETE CASCADE,
	PRIMARY KEY (wizard_id, attachment_id)
);

-- The reference holds the junctions' reverse index
-- (attachment_id, wizard_id) / (partner_id, wizard_id); godo omits it as it
-- omits the reference's other non-unique indexes.
INSERT INTO ir_model (model, name, state, create_date, write_date)
SELECT 'mail.compose.message', 'Email composition wizard', 'manual', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM ir_model WHERE model = 'mail.compose.message');

-- The reference grants base.group_user read + write + create on
-- mail.compose.message and no unlink (ir_model_access 'mail.compose.message'
-- for Internal User, measured: read t, write t, create t, unlink f).
INSERT INTO ir_model_access (
	name, model_id, group_id,
	perm_read, perm_write, perm_create, perm_unlink,
	active, create_date, write_date
)
SELECT 'mail.compose.message.user', m.id, g.id, true, true, true, false, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'mail.compose.message' AND g.name = 'Internal User'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'mail.compose.message.user');
