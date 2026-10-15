package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	mailMessageSubtypeFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"description": registry.NewField("description", "text", "Description", false, false, true, "", "", "", "", nil),
		"internal":    registry.NewField("internal", "boolean", "Internal Only", false, false, true, "", "", "", "", nil),
		"default":     registry.NewField("default", "boolean", "Default", false, false, true, "", "", "", "", nil),
		"sequence":    registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("mail.message.subtype", "mail_message_subtype", "Message Subtypes", "", mailMessageSubtypeFields),
	); err != nil {
		panic(err)
	}

	mailMessageFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"model":        registry.NewField("model", "char", "Model", false, false, true, "", "", "", "", nil),
		"res_id":       registry.NewField("res_id", "integer", "Related Document ID", false, false, true, "", "", "", "", nil),
		"subject":      registry.NewField("subject", "char", "Subject", false, false, true, "", "", "", "", nil),
		"body":         registry.NewField("body", "text", "Body", false, false, true, "", "", "", "", nil),
		"message_type": registry.NewField("message_type", "selection", "Type", true, false, true, "", "", "", "", nil).SetSelection("email", "Email", "comment", "Comment", "email_outgoing", "Outgoing Email", "notification", "Notification", "auto_comment", "Automated Comment", "user_notification", "User Notification", "sms", "SMS", "snailmail", "Snailmail"),
		"subtype_id":   registry.NewField("subtype_id", "many2one", "Subtype", false, false, true, "mail.message.subtype", "", "", "", nil),
		// MAIL-001j: the reference's non-stored mail.message.needaction
		// (mail_message.py: compute='_compute_needaction'). The compute is
		// registered at runtime; see registerMailMessageNeedaction.
		"needaction": registry.NewField("needaction", "boolean", "Need Action", false, true, false, "", "", "", "_compute_needaction", nil),
		// MAIL-001b: the reference's mail.message.attachment_ids is a stored
		// many2many to ir.attachment whose junction table is
		// message_attachment_rel(message_id, attachment_id), measured on the
		// pinned reference (migration 000009 creates it).
		"attachment_ids": registry.NewField("attachment_ids", "many2many", "Attachments", false, false, true, "ir.attachment", "", "", "", nil).SetRelationTable("message_attachment_rel", "message_id", "attachment_id"),
		"author_id":      registry.NewField("author_id", "many2one", "Author", false, false, true, "res.partner", "", "", "", nil),
		"date":           registry.NewField("date", "datetime", "Date", false, false, true, "", "", "", "", nil),
		"record_name":    registry.NewField("record_name", "char", "Record Name", false, false, true, "", "", "", "", nil),
		"create_date":    registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":     registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":     registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":      registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("mail.message", "mail_message", "Messages", "", mailMessageFields),
	); err != nil {
		panic(err)
	}

	// MAIL-001l: the reference declares no audit columns on this join-like
	// model (fields_get of godo_ref_apps returns exactly display_name, email,
	// id, is_active, name, partner_id, res_id, res_model and subtype_ids), so
	// neither does godo. Migration 000015 drops the four columns and the
	// write_date trigger together with this declaration; the create and write
	// paths stamp them only when the registry declares them.
	mailFollowersFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"res_model":   registry.NewField("res_model", "char", "Related Document Model", true, false, true, "", "", "", "", nil),
		"res_id":      registry.NewField("res_id", "integer", "Related Document ID", false, false, true, "", "", "", "", nil),
		"partner_id":  registry.NewField("partner_id", "many2one", "Related Partner", true, false, true, "res.partner", "", "", "", nil),
		"subtype_ids": registry.NewField("subtype_ids", "many2many", "Subtypes", false, false, true, "mail.message.subtype", "", "", "", nil).SetRelationTable("mail_followers_mail_message_subtype_rel", "mail_followers_id", "mail_message_subtype_id"),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("mail.followers", "mail_followers", "Followers", "", mailFollowersFields),
	); err != nil {
		panic(err)
	}

	// MAIL-002a: mail.activity.type and mail.activity. The reference attaches
	// an activity to any mail.thread record through res_model/res_id and types
	// it with mail.activity.type. Only the fields the reference exposes that
	// godo can store are declared here. The reference's computed/related fields
	// (state, display_name, icon-relation, delay_label, mail_template_ids,
	// attachment_ids, calendar_event_id, chaining fields, res_model_id) and the
	// activity views/reminders/calendar/plans are deliberately not built;
	// internal/compatdiff/mail_activity_differential_test.go records them.
	mailActivityTypeFields := map[string]*registry.Field{
		"id":              registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":            registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"summary":         registry.NewField("summary", "char", "Default Summary", false, false, true, "", "", "", "", nil),
		"icon":            registry.NewField("icon", "char", "Icon", false, false, true, "", "", "", "", nil),
		"decoration_type": registry.NewField("decoration_type", "selection", "Decoration Type", false, false, true, "", "", "", "", nil).SetSelection("warning", "Alert", "danger", "Error"),
		"sequence":        registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", nil),
		"category":        registry.NewField("category", "selection", "Action", false, false, true, "", "", "", "", nil).SetSelection("default", "None", "upload_file", "Upload Document", "phonecall", "Phonecall", "meeting", "Meeting"),
		// MAIL-002f: the reference declares res_model as a selection over every
		// ir.model whose is_mail_thread flag is set (the mail module adds that
		// flag in the reference). godo's mail.thread models are the ones
		// internal/models wires the mail.thread methods onto, so the selection
		// offers exactly those values, labelled as the reference labels them.
		// The column stays varchar, matching the reference's storage.
		"res_model": registry.NewField("res_model", "selection", "Model", false, false, true, "", "", "", "", nil).
			SetSelection("res.partner", "Contact", "crm.lead", "Lead/Opportunity", "sale.order", "Sales Order", "project.project", "Project", "project.task", "Task"),
		"default_note":    registry.NewField("default_note", "html", "Default Note", false, false, true, "", "", "", "", nil),
		"default_user_id": registry.NewField("default_user_id", "many2one", "Default User", false, false, true, "res.users", "", "", "", nil),
		"delay_count":     registry.NewField("delay_count", "integer", "Schedule", false, false, true, "", "", "", "", nil),
		"delay_unit":      registry.NewField("delay_unit", "selection", "Delay units", true, false, true, "", "", "", "", nil).SetSelection("days", "days", "weeks", "weeks", "months", "months"),
		"delay_from":      registry.NewField("delay_from", "selection", "Delay Type", true, false, true, "", "", "", "", nil).SetSelection("current_date", "after completion date", "previous_activity", "after previous activity deadline"),
		"keep_done":       registry.NewField("keep_done", "boolean", "Keep Done", false, false, true, "", "", "", "", nil),
		"active":          registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date":     registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":      registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":      registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":       registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		// MAIL-002g: the declared label must be the string the system actually
		// serves in ir_model.name. This singular label was chosen only to dodge
		// ir_model.name's UNIQUE (ir_model_name_key), because crm.activity.type
		// already holds "Activity Types" -- the reference uses the plural.
		// Migration 000066 DROPPED that constraint on 2026-10-15, so the plural
		// is now storable and the mirror (ON CONFLICT DO UPDATE since the same
		// day) would carry it through. Restoring it is a deliberate semantics
		// change owing MAIL-002g a ledger note, and the label-drift guard's
		// duplicate check would still reject it -- see the open owner decision
		// recorded in internal/compatdiff/model_registry_differential_test.go.
		// Until that is answered the singular stays, now by choice rather than
		// by constraint.
		registry.NewModel("mail.activity.type", "mail_activity_type", "Activity Type", "", mailActivityTypeFields),
	); err != nil {
		panic(err)
	}

	mailActivityFields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"res_model": registry.NewField("res_model", "char", "Related Document Model", false, true, true, "", "", "", "", nil),
		// MAIL-002f: the reference declares res_id as many2one_reference, the
		// field that pairs with res_model to point at any mail.thread record.
		// It stores the value in an integer column, so only the declared type
		// changes here; the storage and the stored ids already match and are
		// deliberately left alone.
		"res_id": registry.NewField("res_id", "many2one_reference", "Related Document ID", false, false, true, "", "", "", "", nil),
		// MAIL-002l: the reference's stored res_name compute. fields_get of
		// mail.activity declares it as char "Document Name", readonly true,
		// store true, compute _compute_res_name, depends on res_model/res_id
		// (mail_activity.py:68,144). It holds the related record's display_name,
		// measured on the pinned reference, so unlike state it needs a column;
		// migration 000014 adds it. The compute is registered in
		// internal/models/mail_methods.go.
		"res_name":         registry.NewField("res_name", "char", "Document Name", false, true, true, "", "", "", "_compute_res_name", []string{"res_model", "res_id"}),
		"activity_type_id": registry.NewField("activity_type_id", "many2one", "Activity Type", false, false, true, "mail.activity.type", "", "", "", nil),
		"summary":          registry.NewField("summary", "char", "Summary", false, false, true, "", "", "", "", nil),
		"note":             registry.NewField("note", "html", "Note", false, false, true, "", "", "", "", nil),
		"date_deadline":    registry.NewField("date_deadline", "date", "Due Date", true, false, true, "", "", "", "", nil),
		"date_done":        registry.NewField("date_done", "date", "Done Date", false, true, true, "", "", "", "", nil),
		// MAIL-002k: the reference's non-stored state compute. The four values
		// and their order are the reference's (mail_activity.py:98); the value is
		// derived from active and date_deadline by _compute_state, registered in
		// internal/models/mail_methods.go, so nothing is stored and no migration
		// is involved.
		"state": registry.NewField("state", "selection", "State", false, true, false, "", "", "", "_compute_state", []string{"active", "date_deadline"}).
			SetSelection("overdue", "Overdue", "today", "Today", "planned", "Planned", "done", "Done"),
		"user_id":     registry.NewField("user_id", "many2one", "Assigned to", true, false, true, "res.users", "", "", "", nil),
		"active":      registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		// MAIL-002g: as with mail.activity.type above, the served ir_model.name
		// is "Activity" because crm.activity already holds the plural and
		// migration 000006 seeded this model's singular row to avoid the
		// ir_model_name_key collision. That constraint was dropped by migration
		// 000066 on 2026-10-15, so the plural the reference uses is now
		// storable; restoring it is the same open owner decision noted above.
		registry.NewModel("mail.activity", "mail_activity", "Activity", "", mailActivityFields),
	); err != nil {
		panic(err)
	}

	// MAIL-002d: mail.template, the reference's template model. Only the
	// fields the reference exposes that godo can store and render are declared.
	// The reference renders subject with the inline-template engine and
	// body_html with QWeb by default; godo has no QWeb engine, so render_engine
	// (a godo-side selection, the reference keeps the engine as a field
	// parameter) records which engine a template asks for and message_post_with_source
	// refuses qweb/qweb_view with a clear exclusion error.
	//
	// MAIL-002i adds the recipient and attachment fields that mean something
	// without outgoing e-mail: partner_to, email_to, use_default_to and
	// attachment_ids (measured on the reference with fields_get and a ZQ7
	// probe). The fields that only matter for sending or for QWeb reports --
	// reply_to, scheduled_date, auto_delete, mail_server_id and
	// report_template_ids -- remain gated on those open user decisions and are
	// not declared.
	mailTemplateFields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":           registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		"model_id":       registry.NewField("model_id", "many2one", "Applies to", false, false, true, "ir.model", "", "", "", nil),
		"model":          registry.NewField("model", "char", "Related Document Model", false, false, true, "", "", "", "", nil),
		"subject":        registry.NewField("subject", "char", "Subject", false, false, true, "", "", "", "", nil),
		"body_html":      registry.NewField("body_html", "html", "Body", false, false, true, "", "", "", "", nil),
		"render_engine":  registry.NewField("render_engine", "selection", "Render Engine", false, false, true, "", "", "", "", nil).SetSelection("inline_template", "Inline Template", "qweb", "QWeb", "qweb_view", "QWeb View"),
		"email_from":     registry.NewField("email_from", "char", "From", false, false, true, "", "", "", "", nil),
		"email_to":       registry.NewField("email_to", "char", "To (Emails)", false, false, true, "", "", "", "", nil),
		"partner_to":     registry.NewField("partner_to", "char", "To (Partners)", false, false, true, "", "", "", "", nil),
		"use_default_to": registry.NewField("use_default_to", "boolean", "Default recipients", false, false, true, "", "", "", "", nil),
		"attachment_ids": registry.NewField("attachment_ids", "many2many", "Attachments", false, false, true, "ir.attachment", "", "", "", nil).SetRelationTable("email_template_attachment_rel", "email_template_id", "attachment_id"),
		"user_id":        registry.NewField("user_id", "many2one", "User", false, false, true, "res.users", "", "", "", nil),
		"description":    registry.NewField("description", "text", "Template Description", false, false, true, "", "", "", "", nil),
		"active":         registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date":    registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":     registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":     registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":      registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("mail.template", "mail_template", "Email Templates", "", mailTemplateFields),
	); err != nil {
		panic(err)
	}

	// MAIL-001c: mail.notification, the recipient rows message_post creates.
	// The pinned reference stores no create/write audit columns on this model
	// (no _log_access), so none are declared. Its mail_mail_id (outgoing
	// e-mail), sms_*, letter and failure fields are not built: outgoing e-mail
	// is out of scope. The reference's field labels are used.
	mailNotificationFields := map[string]*registry.Field{
		"id":                  registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"res_partner_id":      registry.NewField("res_partner_id", "many2one", "Recipient", false, false, true, "res.partner", "", "", "", nil),
		"notification_type":   registry.NewField("notification_type", "selection", "Notification Type", true, false, true, "", "", "", "", nil).SetSelection("inbox", "Inbox", "email", "Email", "sms", "SMS", "snail", "Snailmail"),
		"notification_status": registry.NewField("notification_status", "selection", "Status", false, false, true, "", "", "", "", nil).SetSelection("ready", "Ready to Send", "process", "Processing", "pending", "Sent", "sent", "Delivered", "bounce", "Bounced", "exception", "Exception", "canceled", "Cancelled"),
		"is_read":             registry.NewField("is_read", "boolean", "Is Read", false, false, true, "", "", "", "", nil),
		"read_date":           registry.NewField("read_date", "datetime", "Read Date", false, false, true, "", "", "", "", nil),
		"mail_message_id":     registry.NewField("mail_message_id", "many2one", "Message", true, false, true, "mail.message", "", "", "", nil),
		"author_id":           registry.NewField("author_id", "many2one", "Author", false, false, true, "res.partner", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("mail.notification", "mail_notification", "Message Notifications", "", mailNotificationFields),
	); err != nil {
		panic(err)
	}
}
