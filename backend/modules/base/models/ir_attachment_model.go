package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irAttachmentFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"type":         registry.NewField("type", "selection", "Type", false, false, false, "", "", "", "", nil),
		"res_model":    registry.NewField("res_model", "char", "Resource Model", false, false, false, "", "", "", "", nil),
		"res_id":       registry.NewField("res_id", "integer", "Resource ID", false, false, false, "", "", "", "", nil),
		"res_field":    registry.NewField("res_field", "char", "Resource Field", false, false, false, "", "", "", "", nil),
		"datas":        registry.NewField("datas", "binary", "File Content", false, false, false, "", "", "", "", nil),
		"url":          registry.NewField("url", "char", "URL", false, false, false, "", "", "", "", nil),
		"store_fname":  registry.NewField("store_fname", "char", "Stored Filename", false, false, false, "", "", "", "", nil),
		"file_size":    registry.NewField("file_size", "integer", "File Size", false, false, false, "", "", "", "", nil),
		"mimetype":     registry.NewField("mimetype", "char", "Mime Type", false, false, false, "", "", "", "", nil),
		"checksum":     registry.NewField("checksum", "char", "Checksum", false, false, false, "", "", "", "", nil),
		"description":  registry.NewField("description", "text", "Description", false, false, false, "", "", "", "", nil),
		"company_id":   registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
		"public":       registry.NewField("public", "boolean", "Is Public", false, false, false, "", "", "", "", nil),
		"access_token": registry.NewField("access_token", "char", "Access Token", false, false, false, "", "", "", "", nil),
		"active":       registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date":  registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":   registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":   registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":    registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.attachment", "ir_attachment", "Attachment", "", irAttachmentFields),
	); err != nil {
		panic(err)
	}
}
