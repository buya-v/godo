package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irAttachmentFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"type":         registry.NewField("type", "selection", "Type", false, false, true, "", "", "", "", nil),
		"res_model":    registry.NewField("res_model", "char", "Resource Model", false, false, true, "", "", "", "", nil),
		"res_id":       registry.NewField("res_id", "integer", "Resource ID", false, false, true, "", "", "", "", nil),
		"res_field":    registry.NewField("res_field", "char", "Resource Field", false, false, true, "", "", "", "", nil),
		"datas":        registry.NewField("datas", "binary", "File Content", false, false, true, "", "", "", "", nil),
		"url":          registry.NewField("url", "char", "URL", false, false, true, "", "", "", "", nil),
		"store_fname":  registry.NewField("store_fname", "char", "Stored Filename", false, false, true, "", "", "", "", nil),
		"file_size":    registry.NewField("file_size", "integer", "File Size", false, false, true, "", "", "", "", nil),
		"mimetype":     registry.NewField("mimetype", "char", "Mime Type", false, false, true, "", "", "", "", nil),
		"checksum":     registry.NewField("checksum", "char", "Checksum", false, false, true, "", "", "", "", nil),
		"description":  registry.NewField("description", "text", "Description", false, false, true, "", "", "", "", nil),
		"company_id":   registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", nil),
		"public":       registry.NewField("public", "boolean", "Is Public", false, false, true, "", "", "", "", nil),
		"access_token": registry.NewField("access_token", "char", "Access Token", false, false, true, "", "", "", "", nil),
		"active":       registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date":  registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":   registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":   registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":    registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.attachment", "ir_attachment", "Attachment", "", irAttachmentFields),
	); err != nil {
		panic(err)
	}
}
