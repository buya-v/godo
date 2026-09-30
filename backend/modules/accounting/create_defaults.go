package accounting

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	// The reference's account.payment derives several values on create that
	// godo's schema does not default: the company (current company), the date
	// (today), state 'draft', the direction and counterpart kind
	// (payment_type 'inbound', partner_type 'customer'), the journal (the first
	// bank/cash journal) and the outstanding / destination accounts that decide
	// which two accounts action_post's journal entry hits. Without them godo
	// would reject a create the reference accepts, or post to the wrong
	// accounts. The reference recomputes outstanding_account_id and
	// destination_account_id whenever the journal, payment_type or partner_type
	// changes; godo fills them here when the client omitted them, which is the
	// case the REST/JSON-RPC create exercises.
	operations.RegisterCreateDefaults("account.payment", defaultAccountPaymentValues)

	// account.payment.register's default_get answers what the reference's
	// _default_payment_date does: the payment date is today. The reference
	// derives the partner, journal, amount and direction in onchange methods
	// rather than default_get (a live default_get against the pinned reference
	// returns only {"payment_date": ...}), and action_create_payments reads them
	// from the invoice in context active_ids; godo's wizard does the same.
	operations.RegisterModelContextDefaults("account.payment.register", defaultPaymentRegisterValues)

	// account.move.invoice_incoterm_id is a stored compute in the reference
	// (_compute_incoterm depends on company_id and move_type and copies
	// res.company.incoterm_id onto a move whose move_type starts with 'out_').
	// godo has no computes, so the value is served from default_get -- gated on
	// the caller's default_move_type context, exactly the outbound guard -- and
	// filled at create when the client omits it. An inbound or entry move stays
	// empty, matching the reference's startswith('out_') condition.
	operations.RegisterModelContextDefaults("account.move", accountMoveCompanyIncotermDefault)
	operations.RegisterCreateDefaults("account.move", defaultAccountMoveIncotermValues)
}

// defaultPaymentRegisterValues is the register wizard's _default_* stand-in.
// It reads the request context so it can stay silent when the caller opened the
// wizard from nowhere; the reference still answers with today's date then.
func defaultPaymentRegisterValues(_ context.Context, _ *db.Pool, requested []string, kwargs map[string]interface{}) map[string]interface{} {
	if !contains(requested, "payment_date") {
		return nil
	}
	// The context's active invoice is what the wizard is opened from; reading it
	// keeps the hook tied to the request without inventing values the reference
	// does not return from default_get.
	if !hasActiveInvoices(kwargs) {
		return nil
	}
	return map[string]interface{}{"payment_date": time.Now().UTC().Format("2006-01-02")}
}

// hasActiveInvoices reports whether the execute_kw kwargs carry the
// active_model=account.move / active_ids context the web client opens the
// register wizard with.
func hasActiveInvoices(kwargs map[string]interface{}) bool {
	if operations.ContextActiveModel(kwargs) != "account.move" {
		return false
	}
	return len(operations.ContextActiveIDs(kwargs)) > 0
}

// contains reports whether requested holds name.
func contains(requested []string, name string) bool {
	for _, candidate := range requested {
		if candidate == name {
			return true
		}
	}
	return false
}

// defaultAccountPaymentValues fills the account.payment fields the reference
// computes at create time. It never overwrites a client value: an explicit
// journal, date, direction or counterpart is the caller's data.
func defaultAccountPaymentValues(ctx context.Context, dbPool *db.Pool, _ *registry.Registry, values map[string]interface{}) error {
	if _, ok := values["date"]; !ok {
		values["date"] = time.Now().UTC().Format("2006-01-02")
	}
	if _, ok := values["state"]; !ok {
		values["state"] = "draft"
	}
	if _, ok := values["payment_type"]; !ok {
		values["payment_type"] = "inbound"
	}
	if _, ok := values["partner_type"]; !ok {
		values["partner_type"] = "customer"
	}
	// Resolve the journal first: the reference defaults the payment's company
	// to the journal's company, so the company has to follow the journal, not
	// the other way round.
	if _, ok := values["journal_id"]; !ok {
		var journalID int64
		if err := dbPool.QueryRow(ctx,
			`SELECT id FROM account_journal WHERE type IN ('bank', 'cash') ORDER BY id LIMIT 1`).Scan(&journalID); err == nil {
			values["journal_id"] = journalID
		}
	}
	if _, ok := values["company_id"]; !ok {
		if journalID, ok := int64Value(values["journal_id"]); ok {
			var companyID int64
			if err := dbPool.QueryRow(ctx,
				`SELECT company_id FROM account_journal WHERE id = $1 AND company_id IS NOT NULL`, journalID).Scan(&companyID); err == nil {
				values["company_id"] = companyID
			}
		}
		if _, ok := values["company_id"]; !ok {
			var companyID int64
			if err := dbPool.QueryRow(ctx, `SELECT id FROM res_company ORDER BY id LIMIT 1`).Scan(&companyID); err == nil {
				values["company_id"] = companyID
			}
		}
	}
	paymentType, _ := values["payment_type"].(string)
	partnerType, _ := values["partner_type"].(string)
	if _, ok := values["outstanding_account_id"]; !ok {
		code := "101403"
		if paymentType == "outbound" {
			code = "101404"
		}
		if id := accountIDByCode(ctx, dbPool, code); id != 0 {
			values["outstanding_account_id"] = id
		}
	}
	if _, ok := values["destination_account_id"]; !ok {
		code := "121000"
		if partnerType == "supplier" {
			code = "211000"
		}
		if id := accountIDByCode(ctx, dbPool, code); id != 0 {
			values["destination_account_id"] = id
		}
	}
	return nil
}

// int64Value normalises the numeric shapes a many2one value can arrive in
// (JSON-RPC sends a number, the REST adapter may send a string).
func int64Value(value interface{}) (int64, bool) {
	switch typed := value.(type) {
	case int64:
		return typed, true
	case int:
		return int64(typed), true
	case float64:
		return int64(typed), true
	case string:
		var parsed int64
		if _, err := fmt.Sscanf(typed, "%d", &parsed); err == nil {
			return parsed, true
		}
	}
	return 0, false
}

// accountIDByCode resolves an account by its reference code. godo's chart
// codes are unique per company; the first match is the one the reference's
// default chart would name.
func accountIDByCode(ctx context.Context, dbPool *db.Pool, code string) int64 {
	var id int64
	if err := dbPool.QueryRow(ctx,
		`SELECT id FROM account_account WHERE code = $1 ORDER BY id LIMIT 1`, code).Scan(&id); err != nil {
		return 0
	}
	return id
}

// accountMoveCompanyIncotermDefault answers a new account.move's
// invoice_incoterm_id from the company's stored default, the value the
// reference's _compute_incoterm puts on an outbound invoice. It reads the
// caller's default_move_type context so an entry or an inbound move stays
// empty, and stays silent when the company has no default.
func accountMoveCompanyIncotermDefault(ctx context.Context, dbPool *db.Pool, requested []string, kwargs map[string]interface{}) map[string]interface{} {
	if !contains(requested, "invoice_incoterm_id") {
		return nil
	}
	if !outboundMoveType(contextKwargString(kwargs, "default_move_type")) {
		return nil
	}
	if id := companyDefaultIncotermID(ctx, dbPool); id != 0 {
		return map[string]interface{}{"invoice_incoterm_id": id}
	}
	return nil
}

// defaultAccountMoveIncotermValues fills invoice_incoterm_id at create when an
// outbound move arrives without it. It never overwrites a client value, so an
// explicit incoterm (or an explicit empty one) wins, as it does over the
// reference's readonly=False compute.
func defaultAccountMoveIncotermValues(ctx context.Context, dbPool *db.Pool, _ *registry.Registry, values map[string]interface{}) error {
	if _, set := values["invoice_incoterm_id"]; set {
		return nil
	}
	moveType, _ := values["move_type"].(string)
	if !outboundMoveType(moveType) {
		return nil
	}
	if id := companyDefaultIncotermID(ctx, dbPool); id != 0 {
		values["invoice_incoterm_id"] = id
	}
	return nil
}

// outboundMoveType is the reference's `move_type.startswith('out_')` guard:
// only a customer invoice or credit note inherits the company's Incoterm.
func outboundMoveType(moveType string) bool {
	return strings.HasPrefix(moveType, "out_")
}

// contextKwargString reads one context entry from execute_kw kwargs. JSON-RPC
// sends the context as a nested object; anything else yields "".
func contextKwargString(kwargs map[string]interface{}, key string) string {
	context, _ := kwargs["context"].(map[string]interface{})
	value, _ := context[key].(string)
	return value
}

// companyDefaultIncotermID returns the current company's stored Incoterm, or 0
// when the company has none. The column is added by base migration 000007, so
// a missing column or table also answers 0 rather than failing a default.
func companyDefaultIncotermID(ctx context.Context, dbPool *db.Pool) int64 {
	if dbPool == nil {
		return 0
	}
	companyID := operations.CurrentOrganisationID(ctx, dbPool)
	if companyID == 0 {
		return 0
	}
	var incotermID *int64
	if err := dbPool.QueryRow(ctx,
		`SELECT incoterm_id FROM res_company WHERE id = $1`, companyID).Scan(&incotermID); err != nil || incotermID == nil {
		return 0
	}
	return *incotermID
}
