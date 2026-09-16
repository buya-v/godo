package models

import "github.com/buya-v/godo/internal/orm/registry"

// MAIL-002j: mail.compose.message, the reference's composition wizard, in
// comment mode (posting a note on a record).
//
// The field set mirrors what the pinned Odoo 18 reference stores for the
// comment-mode contract, measured with fields_get on godo_ref_apps: the model
// is a transient wizard whose create copies the related document
// (default_model/default_res_ids), the caller's composer values and, when a
// template is selected, the template's rendered subject/body, attachments and
// partner_to recipients. internal/models/mail_compose_message_methods.go fills
// those in on create and posts the note through the existing message_post path
// (mailPostRecordMessage), which is what action_send_mail does in comment mode.
//
// GATED, not built: the send / mass-mail / email composition mode and the
// fields it needs (email_from, email_to, reply_to, mail_server_id,
// scheduled_date, force_send, auto_delete and friends) depend on the
// outgoing-mail decision (mail.mail/MTA) that is still open, so no delivery
// column is registered here.
func init() {
	composeMessageFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"subject":          registry.NewField("subject", "char", "Subject", false, false, true, "", "", "", "", nil),
		"body":             registry.NewField("body", "html", "Contents", false, false, true, "", "", "", "", nil),
		"template_id":      registry.NewField("template_id", "many2one", "Use template", false, false, true, "mail.template", "", "", "", nil),
		"composition_mode": registry.NewField("composition_mode", "selection", "Composition mode", false, false, true, "", "", "", "", nil).SetSelection("comment", "Post on a document", "mass_mail", "Email Mass Mailing"),
		"model":            registry.NewField("model", "char", "Related Document Model", false, false, true, "", "", "", "", nil),
		"res_ids":          registry.NewField("res_ids", "text", "Related Document IDs", false, false, true, "", "", "", "", nil),
		"record_name":      registry.NewField("record_name", "char", "Record Name", false, false, true, "", "", "", "", nil),
		"message_type":     registry.NewField("message_type", "selection", "Type", true, false, true, "", "", "", "", nil).SetSelection("auto_comment", "Automated Targeted Notification", "comment", "Comment", "notification", "System notification"),
		"subtype_id":       registry.NewField("subtype_id", "many2one", "Subtype", false, false, true, "mail.message.subtype", "", "", "", nil),
		"author_id":        registry.NewField("author_id", "many2one", "Author", false, false, true, "res.partner", "", "", "", nil),
		"partner_ids":      registry.NewField("partner_ids", "many2many", "Additional Contacts", false, false, true, "res.partner", "", "", "", nil).SetRelationTable("mail_compose_message_res_partner_rel", "wizard_id", "partner_id"),
		"attachment_ids":   registry.NewField("attachment_ids", "many2many", "Attachments", false, false, true, "ir.attachment", "", "", "", nil).SetRelationTable("mail_compose_message_ir_attachments_rel", "wizard_id", "attachment_id"),
		"create_date":      registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":       registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":       registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":        registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewTransientModel("mail.compose.message", "mail_compose_message", "Email composition wizard", composeMessageFields),
	); err != nil {
		panic(err)
	}
}
