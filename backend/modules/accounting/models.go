package accounting

import (
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	reg := registry.GetRegistry()

	// Account Type model
	accountTypeFields := map[string]*registry.Field{
		"name":                    registry.NewField("name", "char", "Type Name", true, false, true, "", "", "", "", []string{}),
		"type":                    registry.NewField("type", "selection", "Type", true, false, true, "", "", "", "", []string{}),
		"include_initial_balance": registry.NewField("include_initial_balance", "boolean", "Bring Accounts Balance Forward", false, false, true, "", "", "", "", []string{}),
	}
	accountTypeModel := registry.NewModel("account.account.type", "account_account_type", "Account Type", "accounting", accountTypeFields)
	reg.Register(accountTypeModel)

	// Account model
	accountFields := map[string]*registry.Field{
		"code":          registry.NewField("code", "char", "Code", true, false, true, "", "", "", "", []string{}),
		"name":          registry.NewField("name", "char", "Account Name", true, false, true, "", "", "", "", []string{}),
		"user_type_id":  registry.NewField("user_type_id", "many2one", "Type", false, false, true, "account.account.type", "", "", "", []string{}),
		"internal_type": registry.NewField("internal_type", "selection", "Internal Type", false, false, true, "", "", "", "", []string{}),
		"reconcile":     registry.NewField("reconcile", "boolean", "Allow Reconciliation", false, false, true, "", "", "", "", []string{}),
		"deprecated":    registry.NewField("deprecated", "boolean", "Deprecated", false, false, true, "", "", "", "", []string{}),
		"company_id":    registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
	}
	accountModel := registry.NewModel("account.account", "account_account", "Account", "accounting", accountFields)
	reg.Register(accountModel)

	// Journal model
	journalFields := map[string]*registry.Field{
		"name":               registry.NewField("name", "char", "Journal Name", true, false, true, "", "", "", "", []string{}),
		"code":               registry.NewField("code", "char", "Short Code", true, false, true, "", "", "", "", []string{}),
		"type":               registry.NewField("type", "selection", "Type", true, false, true, "", "", "", "", []string{}),
		"default_account_id": registry.NewField("default_account_id", "many2one", "Default Account", false, false, true, "account.account", "", "", "", []string{}),
		"company_id":         registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
		"active":             registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
	}
	journalModel := registry.NewModel("account.journal", "account_journal", "Journal", "accounting", journalFields)
	reg.Register(journalModel)

	// Journal Entry model
	moveFields := map[string]*registry.Field{
		"name":         registry.NewField("name", "char", "Number", true, false, true, "", "", "", "", []string{}),
		"date":         registry.NewField("date", "date", "Date", true, false, true, "", "", "", "", []string{}),
		"ref":          registry.NewField("ref", "char", "Reference", false, false, true, "", "", "", "", []string{}),
		"state":        registry.NewField("state", "selection", "Status", false, false, true, "", "", "", "", []string{}),
		"move_type":    registry.NewField("move_type", "selection", "Type", false, false, true, "", "", "", "", []string{}),
		"journal_id":   registry.NewField("journal_id", "many2one", "Journal", true, false, true, "account.journal", "", "", "", []string{}),
		"partner_id":   registry.NewField("partner_id", "many2one", "Partner", false, false, true, "res.partner", "", "", "", []string{}),
		"amount_total": registry.NewField("amount_total", "float", "Total", false, true, true, "", "", "", "", []string{}),
		"company_id":   registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
	}
	moveModel := registry.NewModel("account.move", "account_move", "Journal Entry", "accounting", moveFields)
	reg.Register(moveModel)

	// Journal Entry Line model
	lineFields := map[string]*registry.Field{
		"move_id":    registry.NewField("move_id", "many2one", "Journal Entry", true, false, true, "account.move", "", "", "", []string{}),
		"account_id": registry.NewField("account_id", "many2one", "Account", true, false, true, "account.account", "", "", "", []string{}),
		"partner_id": registry.NewField("partner_id", "many2one", "Partner", false, false, true, "res.partner", "", "", "", []string{}),
		"name":       registry.NewField("name", "char", "Label", false, false, true, "", "", "", "", []string{}),
		"debit":      registry.NewField("debit", "float", "Debit", false, false, true, "", "", "", "", []string{}),
		"credit":     registry.NewField("credit", "float", "Credit", false, false, true, "", "", "", "", []string{}),
		"balance":    registry.NewField("balance", "float", "Balance", false, true, true, "", "", "", "", []string{}),
		"date":       registry.NewField("date", "date", "Date", false, false, true, "", "", "", "", []string{}),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
	}
	lineModel := registry.NewModel("account.move.line", "account_move_line", "Journal Item", "accounting", lineFields)
	reg.Register(lineModel)
}
