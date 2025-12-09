package models

import (
	"github.com/odoo-core/platform/internal/orm/registry"
)

// LoadCoreModels loads core system models
func LoadCoreModels(reg *registry.Registry) error {
	// Register res.users model
	if err := reg.Register(&registry.Model{
		Name:        "res.users",
		Table:       "res_users",
		Description: "Users",
		Fields: map[string]*registry.Field{
			"id": {
				Name:        "id",
				Type:        "integer",
				Description: "ID",
				Required:    false,
				Readonly:    true,
			},
			"name": {
				Name:        "name",
				Type:        "char",
				Description: "Name",
				Required:    true,
			},
			"login": {
				Name:        "login",
				Type:        "char",
				Description: "Login",
				Required:    true,
			},
			"email": {
				Name:        "email",
				Type:        "char",
				Description: "Email",
				Required:    false,
			},
			"password": {
				Name:        "password",
				Type:        "char",
				Description: "Password",
				Required:    false, // Will be set to default if not provided
			},
			"active": {
				Name:        "active",
				Type:        "boolean",
				Description: "Active",
				Required:    false,
			},
			"is_superuser": {
				Name:        "is_superuser",
				Type:        "boolean",
				Description: "Is Superuser",
				Required:    false,
			},
			"created_at": {
				Name:        "created_at",
				Type:        "datetime",
				Description: "Created At",
				Required:    false,
				Readonly:    true,
			},
			"updated_at": {
				Name:        "updated_at",
				Type:        "datetime",
				Description: "Updated At",
				Required:    false,
				Readonly:    true,
			},
		},
	}); err != nil {
		return err
	}

	// Register ir.model model
	if err := reg.Register(&registry.Model{
		Name:        "ir.model",
		Table:       "ir_model",
		Description: "Models",
		Fields: map[string]*registry.Field{
			"id": {
				Name:        "id",
				Type:        "integer",
				Description: "ID",
				Required:    false,
				Readonly:    true,
			},
			"name": {
				Name:        "name",
				Type:        "char",
				Description: "Model Name",
				Required:    true,
			},
			"model": {
				Name:        "model",
				Type:        "char",
				Description: "Model Technical Name",
				Required:    true,
			},
			"state": {
				Name:        "state",
				Type:        "char",
				Description: "State",
				Required:    false,
			},
		},
	}); err != nil {
		return err
	}

	// Register ir.model.fields model
	if err := reg.Register(&registry.Model{
		Name:        "ir.model.fields",
		Table:       "ir_model_fields",
		Description: "Model Fields",
		Fields: map[string]*registry.Field{
			"id": {
				Name:        "id",
				Type:        "integer",
				Description: "ID",
				Required:    false,
				Readonly:    true,
			},
			"name": {
				Name:        "name",
				Type:        "char",
				Description: "Field Name",
				Required:    true,
			},
			"model_id": {
				Name:        "model_id",
				Type:        "many2one",
				Description: "Model",
				Required:    true,
				Relation:    "ir.model",
			},
			"field_description": {
				Name:        "field_description",
				Type:        "char",
				Description: "Field Description",
				Required:    false,
			},
			"ttype": {
				Name:        "ttype",
				Type:        "char",
				Description: "Field Type",
				Required:    true,
			},
		},
	}); err != nil {
		return err
	}

	// Register res.partner model
	if err := reg.Register(&registry.Model{
		Name:        "res.partner",
		Table:       "res_partner",
		Description: "Partners",
		Fields: map[string]*registry.Field{
			"id": {
				Name:        "id",
				Type:        "integer",
				Description: "ID",
				Required:    false,
				Readonly:    true,
			},
			"name": {
				Name:        "name",
				Type:        "char",
				Description: "Name",
				Required:    true,
			},
			"email": {
				Name:        "email",
				Type:        "char",
				Description: "Email",
				Required:    false,
			},
			"phone": {
				Name:        "phone",
				Type:        "char",
				Description: "Phone",
				Required:    false,
			},
			"address": {
				Name:        "address",
				Type:        "char",
				Description: "Address",
				Required:    false,
			},
			"city": {
				Name:        "city",
				Type:        "char",
				Description: "City",
				Required:    false,
			},
			"country": {
				Name:        "country",
				Type:        "char",
				Description: "Country",
				Required:    false,
			},
			"website": {
				Name:        "website",
				Type:        "char",
				Description: "Website",
				Required:    false,
			},
			"is_company": {
				Name:        "is_company",
				Type:        "boolean",
				Description: "Is Company",
				Required:    false,
			},
			"active": {
				Name:        "active",
				Type:        "boolean",
				Description: "Active",
				Required:    false,
			},
			"display_name": {
				Name:        "display_name",
				Type:        "char",
				Description: "Display Name",
				Required:    false,
				Readonly:    true,
				Store:       false, // Non-stored computed field
				Compute:     "_compute_display_name",
				Depends:     []string{"name"},
			},
			"created_at": {
				Name:        "created_at",
				Type:        "datetime",
				Description: "Created At",
				Required:    false,
				Readonly:    true,
			},
			"updated_at": {
				Name:        "updated_at",
				Type:        "datetime",
				Description: "Updated At",
				Required:    false,
				Readonly:    true,
			},
		},
	}); err != nil {
		return err
	}

	// Register res.company model
	if err := reg.Register(&registry.Model{
		Name:        "res.company",
		Table:       "res_company",
		Description: "Companies",
		Fields: map[string]*registry.Field{
			"id": {
				Name:        "id",
				Type:        "integer",
				Description: "ID",
				Required:    false,
				Readonly:    true,
			},
			"name": {
				Name:        "name",
				Type:        "char",
				Description: "Company Name",
				Required:    true,
			},
			"email": {
				Name:        "email",
				Type:        "char",
				Description: "Email",
				Required:    false,
			},
			"phone": {
				Name:        "phone",
				Type:        "char",
				Description: "Phone",
				Required:    false,
			},
			"website": {
				Name:        "website",
				Type:        "char",
				Description: "Website",
				Required:    false,
			},
			"logo": {
				Name:        "logo",
				Type:        "char",
				Description: "Logo URL",
				Required:    false,
			},
			"tax_id": {
				Name:        "tax_id",
				Type:        "char",
				Description: "Tax ID",
				Required:    false,
			},
			"registration_number": {
				Name:        "registration_number",
				Type:        "char",
				Description: "Registration Number",
				Required:    false,
			},
			"active": {
				Name:        "active",
				Type:        "boolean",
				Description: "Active",
				Required:    false,
			},
			"created_at": {
				Name:        "created_at",
				Type:        "datetime",
				Description: "Created At",
				Required:    false,
				Readonly:    true,
			},
			"updated_at": {
				Name:        "updated_at",
				Type:        "datetime",
				Description: "Updated At",
				Required:    false,
				Readonly:    true,
			},
		},
	}); err != nil {
		return err
	}

	// Register res.groups model
	if err := reg.Register(&registry.Model{
		Name:        "res.groups",
		Table:       "res_groups",
		Description: "User Groups",
		Fields: map[string]*registry.Field{
			"id": {
				Name:        "id",
				Type:        "integer",
				Description: "ID",
				Required:    false,
				Readonly:    true,
			},
			"name": {
				Name:        "name",
				Type:        "char",
				Description: "Name",
				Required:    true,
			},
			"created_at": {
				Name:        "created_at",
				Type:        "datetime",
				Description: "Created At",
				Required:    false,
				Readonly:    true,
			},
			"updated_at": {
				Name:        "updated_at",
				Type:        "datetime",
				Description: "Updated At",
				Required:    false,
				Readonly:    true,
			},
		},
	}); err != nil {
		return err
	}

	// Register ir.model.access model
	if err := reg.Register(&registry.Model{
		Name:        "ir.model.access",
		Table:       "ir_model_access",
		Description: "Access Rights",
		Fields: map[string]*registry.Field{
			"id": {
				Name:        "id",
				Type:        "integer",
				Description: "ID",
				Required:    false,
				Readonly:    true,
			},
			"name": {
				Name:        "name",
				Type:        "char",
				Description: "Name",
				Required:    true,
			},
			"model_id": {
				Name:        "model_id",
				Type:        "many2one",
				Description: "Model",
				Required:    true,
				Relation:    "ir.model",
			},
			"group_id": {
				Name:        "group_id",
				Type:        "many2one",
				Description: "Group",
				Required:    false,
				Relation:    "res.groups",
			},
			"perm_read": {
				Name:        "perm_read",
				Type:        "boolean",
				Description: "Read Permission",
				Required:    false,
			},
			"perm_write": {
				Name:        "perm_write",
				Type:        "boolean",
				Description: "Write Permission",
				Required:    false,
			},
			"perm_create": {
				Name:        "perm_create",
				Type:        "boolean",
				Description: "Create Permission",
				Required:    false,
			},
			"perm_unlink": {
				Name:        "perm_unlink",
				Type:        "boolean",
				Description: "Delete Permission",
				Required:    false,
			},
			"active": {
				Name:        "active",
				Type:        "boolean",
				Description: "Active",
				Required:    false,
			},
			"created_at": {
				Name:        "created_at",
				Type:        "datetime",
				Description: "Created At",
				Required:    false,
				Readonly:    true,
			},
			"updated_at": {
				Name:        "updated_at",
				Type:        "datetime",
				Description: "Updated At",
				Required:    false,
				Readonly:    true,
			},
		},
	}); err != nil {
		return err
	}

	// Register ir.rule model
	if err := reg.Register(&registry.Model{
		Name:        "ir.rule",
		Table:       "ir_rule",
		Description: "Record Rules",
		Fields: map[string]*registry.Field{
			"id": {
				Name:        "id",
				Type:        "integer",
				Description: "ID",
				Required:    false,
				Readonly:    true,
			},
			"name": {
				Name:        "name",
				Type:        "char",
				Description: "Name",
				Required:    true,
			},
			"model_id": {
				Name:        "model_id",
				Type:        "many2one",
				Description: "Model",
				Required:    true,
				Relation:    "ir.model",
			},
			"domain": {
				Name:        "domain",
				Type:        "text",
				Description: "Domain",
				Required:    false,
			},
			"groups_ids": {
				Name:        "groups_ids",
				Type:        "text",
				Description: "Groups",
				Required:    false,
			},
			"active": {
				Name:        "active",
				Type:        "boolean",
				Description: "Active",
				Required:    false,
			},
			"global": {
				Name:        "global",
				Type:        "boolean",
				Description: "Global",
				Required:    false,
			},
			"created_at": {
				Name:        "created_at",
				Type:        "datetime",
				Description: "Created At",
				Required:    false,
				Readonly:    true,
			},
			"updated_at": {
				Name:        "updated_at",
				Type:        "datetime",
				Description: "Updated At",
				Required:    false,
				Readonly:    true,
			},
		},
	}); err != nil {
		return err
	}

	return nil
}

