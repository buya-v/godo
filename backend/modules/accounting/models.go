package accounting

import (
	"godo/internal/orm/registry"
)

// RegisterModels registers Accounting models
func RegisterModels(reg *registry.Registry) {
	// Account model
	accountFields := map[string]*registry.Field{
		"code":       registry.NewField("code", "char", "Code", true, false, true, "", "", "", "", []string{}),
		"name":       registry.NewField("name", "char", "Account Name", true, false, true, "", "", "", "", []string{}),
		"type":       registry.NewField("type", "selection", "Type", false, false, true, "", "", "", "", []string{}), // asset, liability, equity, income, expense
		"parent_id":  registry.NewField("parent_id", "many2one", "Parent Account", false, false, true, "account.account", "", "", "", []string{}),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
	}
	accountModel := registry.NewModel("account.account", "account_account", "Account", "base", accountFields)
	reg.Register(accountModel)

	// Journal Entry model
	moveFields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Number", true, false, true, "", "", "", "", []string{}),
		"date":       registry.NewField("date", "date", "Date", false, false, true, "", "", "", "", []string{}),
		"ref":        registry.NewField("ref", "char", "Reference", false, false, true, "", "", "", "", []string{}),
		"state":      registry.NewField("state", "selection", "Status", false, false, true, "", "", "", "", []string{}), // draft, posted
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
	}
	moveModel := registry.NewModel("account.move", "account_move", "Journal Entry", "base", moveFields)
	reg.Register(moveModel)

	// Journal Entry Line model
	lineFields := map[string]*registry.Field{
		"move_id":    registry.NewField("move_id", "many2one", "Journal Entry", true, false, true, "account.move", "", "", "", []string{}),
		"account_id": registry.NewField("account_id", "many2one", "Account", true, false, true, "account.account", "", "", "", []string{}),
		"name":       registry.NewField("name", "char", "Label", false, false, true, "", "", "", "", []string{}),
		"debit":      registry.NewField("debit", "float", "Debit", false, false, true, "", "", "", "", []string{}),
		"credit":     registry.NewField("credit", "float", "Credit", false, false, true, "", "", "", "", []string{}),
	}
	lineModel := registry.NewModel("account.move.line", "account_move_line", "Journal Item", "base", lineFields)
	reg.Register(lineModel)
}
