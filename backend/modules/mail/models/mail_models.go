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
}
