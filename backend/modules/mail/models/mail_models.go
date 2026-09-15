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
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, true, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, true, "", "", "", "", nil),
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
		"body":         registry.NewField("body", "text", "Body", false, false, true, "", "", "", "", nil),
		"message_type": registry.NewField("message_type", "selection", "Type", true, false, true, "", "", "", "", nil).SetSelection("email", "Email", "comment", "Comment", "email_outgoing", "Outgoing Email", "notification", "Notification", "auto_comment", "Automated Comment", "user_notification", "User Notification", "sms", "SMS", "snailmail", "Snailmail"),
		"subtype_id":   registry.NewField("subtype_id", "many2one", "Subtype", false, false, true, "mail.message.subtype", "", "", "", nil),
		"author_id":    registry.NewField("author_id", "many2one", "Author", false, false, true, "res.partner", "", "", "", nil),
		"date":         registry.NewField("date", "datetime", "Date", false, false, true, "", "", "", "", nil),
		"record_name":  registry.NewField("record_name", "char", "Record Name", false, false, true, "", "", "", "", nil),
		"create_date":  registry.NewField("create_date", "datetime", "Created At", false, true, true, "", "", "", "", nil),
		"write_date":   registry.NewField("write_date", "datetime", "Updated At", false, true, true, "", "", "", "", nil),
		"create_uid":   registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":    registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("mail.message", "mail_message", "Messages", "", mailMessageFields),
	); err != nil {
		panic(err)
	}

	mailFollowersFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"res_model":   registry.NewField("res_model", "char", "Related Document Model", true, false, true, "", "", "", "", nil),
		"res_id":      registry.NewField("res_id", "integer", "Related Document ID", false, false, true, "", "", "", "", nil),
		"partner_id":  registry.NewField("partner_id", "many2one", "Related Partner", true, false, true, "res.partner", "", "", "", nil),
		"subtype_ids": registry.NewField("subtype_ids", "many2many", "Subtypes", false, false, true, "mail.message.subtype", "", "", "", nil).SetRelationTable("mail_followers_mail_message_subtype_rel", "mail_followers_id", "mail_message_subtype_id"),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, true, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, true, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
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
		"res_model":       registry.NewField("res_model", "char", "Model", false, false, true, "", "", "", "", nil),
		"default_note":    registry.NewField("default_note", "html", "Default Note", false, false, true, "", "", "", "", nil),
		"default_user_id": registry.NewField("default_user_id", "many2one", "Default User", false, false, true, "res.users", "", "", "", nil),
		"delay_count":     registry.NewField("delay_count", "integer", "Schedule", false, false, true, "", "", "", "", nil),
		"delay_unit":      registry.NewField("delay_unit", "selection", "Delay units", true, false, true, "", "", "", "", nil).SetSelection("days", "days", "weeks", "weeks", "months", "months"),
		"delay_from":      registry.NewField("delay_from", "selection", "Delay Type", true, false, true, "", "", "", "", nil).SetSelection("current_date", "after completion date", "previous_activity", "after previous activity deadline"),
		"keep_done":       registry.NewField("keep_done", "boolean", "Keep Done", false, false, true, "", "", "", "", nil),
		"active":          registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date":     registry.NewField("create_date", "datetime", "Created At", false, true, true, "", "", "", "", nil),
		"write_date":      registry.NewField("write_date", "datetime", "Updated At", false, true, true, "", "", "", "", nil),
		"create_uid":      registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":       registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("mail.activity.type", "mail_activity_type", "Activity Types", "", mailActivityTypeFields),
	); err != nil {
		panic(err)
	}

	mailActivityFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"res_model":        registry.NewField("res_model", "char", "Related Document Model", false, true, true, "", "", "", "", nil),
		"res_id":           registry.NewField("res_id", "integer", "Related Document ID", false, false, true, "", "", "", "", nil),
		"activity_type_id": registry.NewField("activity_type_id", "many2one", "Activity Type", false, false, true, "mail.activity.type", "", "", "", nil),
		"summary":          registry.NewField("summary", "char", "Summary", false, false, true, "", "", "", "", nil),
		"note":             registry.NewField("note", "html", "Note", false, false, true, "", "", "", "", nil),
		"date_deadline":    registry.NewField("date_deadline", "date", "Due Date", true, false, true, "", "", "", "", nil),
		"date_done":        registry.NewField("date_done", "date", "Done Date", false, true, true, "", "", "", "", nil),
		"user_id":          registry.NewField("user_id", "many2one", "Assigned to", true, false, true, "res.users", "", "", "", nil),
		"active":           registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date":      registry.NewField("create_date", "datetime", "Created At", false, true, true, "", "", "", "", nil),
		"write_date":       registry.NewField("write_date", "datetime", "Updated At", false, true, true, "", "", "", "", nil),
		"create_uid":       registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":        registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("mail.activity", "mail_activity", "Activities", "", mailActivityFields),
	); err != nil {
		panic(err)
	}
}
