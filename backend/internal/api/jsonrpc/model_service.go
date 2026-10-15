package jsonrpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
)

type modelCall struct {
	Model  string
	Method string
	Args   []interface{}
	Kwargs map[string]interface{}
}

type modelCallParams struct {
	Service string                 `json:"service"`
	Method  string                 `json:"method"`
	Args    []interface{}          `json:"args"`
	Model   string                 `json:"model"`
	Kwargs  map[string]interface{} `json:"kwargs"`
}

// RegisterModelService registers the Odoo-shaped "call" method on a JSON-RPC
// server. Authentication remains JWT-based and is supplied through the HTTP
// request context by godo middleware.
// rowID extracts a record id from a read row. The driver's Go type follows the
// column type -- an INTEGER primary key arrives as int32, a BIGINT one as
// int64 -- so asserting a single type silently yielded 0 and made name_get and
// name_search return unusable references.
func rowID(row map[string]interface{}) int64 {
	switch value := row["id"].(type) {
	case int64:
		return value
	case int32:
		return int64(value)
	case int:
		return int64(value)
	case float64:
		return int64(value)
	}
	return 0
}

// recordNameField mirrors Odoo's _rec_name: a model labels its records with
// its "name" field when it has one, falling back to "x_name" for models created
// through the UI. An empty result means the model has no display-name field, so
// name_create cannot fabricate a record and answers false.
func recordNameField(model *registry.Model) string {
	if _, ok := model.Fields()["name"]; ok {
		return "name"
	}
	if _, ok := model.Fields()["x_name"]; ok {
		return "x_name"
	}
	return ""
}

// RegisterModelService registers the model `call` method. constraints is the
// validator the model constraints are registered on (the REST router's); each
// call binds a copy of it to its transaction. A fresh validator per call, as
// before, carried none of the registered constraints, so JSON-RPC creates and
// writes skipped them.
func RegisterModelService(server *Server, dbPool *db.Pool, reg *registry.Registry, constraints *constraint.Validator) {
	// The envelope resolves a PostgreSQL integrity failure back to the model
	// that owns the table and its _sql_constraints messages.
	server.registry = reg
	server.RegisterContextMethod("call", func(ctx context.Context, params json.RawMessage) (interface{}, error) {
		call, err := parseModelCall(params)
		if err != nil {
			return nil, err
		}
		return executeInTransaction(ctx, dbPool, reg, constraints, call)
	})
}

// concurrencyErrorCodes are the PostgreSQL transaction-abort SQLSTATEs the
// reference's RPC layer retries, mirroring PG_CONCURRENCY_ERRORS_TO_RETRY in
// odoo/service/model.py: LOCK_NOT_AVAILABLE, SERIALIZATION_FAILURE and
// DEADLOCK_DETECTED. A call that hits one of them is rolled back and re-run
// from a fresh transaction.
var concurrencyErrorCodes = map[string]bool{
	"55P03": true, // lock_not_available
	"40001": true, // serialization_failure
	"40P01": true, // deadlock_detected
}

// maxTriesOnConcurrencyFailure mirrors MAX_TRIES_ON_CONCURRENCY_FAILURE in the
// reference: a call is attempted at most this many times before the last error
// is surfaced.
const maxTriesOnConcurrencyFailure = 5

// retrySleep pauses between concurrency retries. It is a package variable so
// tests can shrink or record the wait; production sleeps the reference's
// random.uniform(0.0, 2 ** tryno) seconds.
var retrySleep = func(d time.Duration) { time.Sleep(d) }

// concurrencyRetryDelay is the reference's randomised backoff for a retry
// after attempt tryno (1-based): a uniform draw in [0, 2**tryno) seconds.
func concurrencyRetryDelay(tryno int) time.Duration {
	seconds := rand.Float64() * math.Pow(2, float64(tryno))
	return time.Duration(seconds * float64(time.Second))
}

// isConcurrencyError reports whether err carries a PostgreSQL error code the
// reference retries. Any other error -- including an ordinary model failure or
// a wrapping error -- is not retried.
func isConcurrencyError(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return concurrencyErrorCodes[pgErr.Code]
}

// executeInTransaction runs one call as one transaction, retrying the whole
// call when it fails with a concurrency error, as service.model.retrying does
// in the reference. The transaction is rolled back before each retry, so a
// failed attempt leaves nothing behind and its after-commit effects never run;
// only the attempt that commits runs them, exactly once. Any non-concurrency
// error, and the error from the final attempt, is returned unchanged.
//
// A retry only rolls back the call's transaction. Work godo commits outside
// it -- a standard (non-no_gap) sequence draws in its own committed
// transaction behind the process mutex -- is already durable and is not undone
// by a retry, exactly as the reference leaves an independently committed draw
// in place when its RPC layer retries.
func executeInTransaction(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, constraints *constraint.Validator, call modelCall) (interface{}, error) {
	var lastErr error
	for tryno := 1; tryno <= maxTriesOnConcurrencyFailure; tryno++ {
		result, err := executeInTransactionAttempt(ctx, dbPool, reg, constraints, call)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if !isConcurrencyError(err) {
			// An ordinary failure is not retried; surface it as is.
			return nil, err
		}
		if tryno == maxTriesOnConcurrencyFailure {
			break
		}
		retrySleep(concurrencyRetryDelay(tryno))
	}
	return nil, lastErr
}

// executeInTransactionAttempt runs one call as one transaction, as every Odoo
// RPC call is: a call that fails part-way leaves nothing behind. Without it a
// create whose many2many link failed kept its parent row, and a write over
// several ids that failed on the third kept the first two.
//
// Everything the call touches uses the transaction: the ORM operations get
// the transaction-bound pool, the recompute manager and constraint validator
// are built on it, and the environment's DB() returns it, so computed-field
// functions and model methods -- which reach the database through the
// environment -- see the call's own uncommitted rows. Cache evictions and the
// security reload are collected and run only after the commit.
func executeInTransactionAttempt(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, constraints *constraint.Validator, call modelCall) (interface{}, error) {
	tx, err := dbPool.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			// Also reached on panic, so the connection is never leaked.
			_ = tx.Rollback()
		}
	}()

	txPool := tx.Pool()
	callCtx, effects := operations.WithAfterCommit(ctx)
	if envObj, ok := env.FromContext(callCtx); ok && envObj != nil {
		callCtx = env.WithEnv(callCtx, applyCallContext(envObj, call.Kwargs).WithDB(txPool))
	}
	// A JSON-RPC caller may name the companies it wants to read, mirroring the
	// reference's context.allowed_company_ids; the ORM restricts matching reads
	// to that set. A company outside the caller's memberships is refused here,
	// before any statement runs.
	scopedCtx, scopeErr := operations.ApplyAllowedOrganisationScope(callCtx, contextAllowedCompanyIDs(call.Kwargs))
	if scopeErr != nil {
		return nil, scopeErr
	}
	callCtx = scopedCtx

	// Pending recomputations are per call: a process-wide manager let one
	// call's ProcessPending drain another call's marks and recompute them
	// under the wrong context. The dependency graph and method registry stay
	// shared.
	recompute := computed.NewRecomputeManager(txPool)
	result, err := executeModelCall(callCtx, txPool, reg, recompute, constraints.WithDB(txPool), call)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	effects.Run(ctx)
	return result, nil
}

func parseModelCall(raw json.RawMessage) (modelCall, error) {
	var params modelCallParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return modelCall{}, fmt.Errorf("invalid call parameters: %w", err)
	}

	if params.Model != "" {
		return validateModelCall(modelCall{Model: params.Model, Method: params.Method, Args: params.Args, Kwargs: params.Kwargs})
	}
	if params.Service != "object" || params.Method != "execute_kw" {
		return modelCall{}, fmt.Errorf("unsupported service call %q.%q", params.Service, params.Method)
	}

	// godo's documented JWT form omits database/user/password:
	// [model, method, args, kwargs]. The standard Odoo transport form is also
	// accepted, but its credential slots are ignored; a valid godo request
	// identity must still be present in the HTTP context.
	var offset int
	switch len(params.Args) {
	case 3, 4:
		offset = 0
	case 6, 7:
		offset = 3
	default:
		return modelCall{}, fmt.Errorf("execute_kw expects 3/4 JWT arguments or 6/7 Odoo-shaped arguments, got %d", len(params.Args))
	}

	model, ok := params.Args[offset].(string)
	if !ok {
		return modelCall{}, fmt.Errorf("execute_kw model must be a string")
	}
	method, ok := params.Args[offset+1].(string)
	if !ok {
		return modelCall{}, fmt.Errorf("execute_kw method must be a string")
	}
	args, ok := params.Args[offset+2].([]interface{})
	if !ok {
		return modelCall{}, fmt.Errorf("execute_kw args must be an array")
	}
	kwargs := map[string]interface{}{}
	if len(params.Args) > offset+3 {
		var ok bool
		kwargs, ok = params.Args[offset+3].(map[string]interface{})
		if !ok {
			return modelCall{}, fmt.Errorf("execute_kw kwargs must be an object")
		}
	}
	return validateModelCall(modelCall{Model: model, Method: method, Args: args, Kwargs: kwargs})
}

func validateModelCall(call modelCall) (modelCall, error) {
	if call.Model == "" || call.Method == "" {
		return modelCall{}, fmt.Errorf("model and method are required")
	}
	if call.Args == nil {
		call.Args = []interface{}{}
	}
	if call.Kwargs == nil {
		call.Kwargs = map[string]interface{}{}
	}
	return call, nil
}

// modelMethodNeedsReadAccess reports whether a JSON-RPC model method returns
// record data and therefore requires the caller's read ACL on the model. It
// mirrors the reference, where search/search_count/search_read/read/read_group
// and name_get/name_search all refuse an ungranted model with AccessError.
// Metadata methods (fields_get, fields_view_get, get_views, check_access_rights)
// and the write methods (which check their own ACL in the ORM) are excluded.
func modelMethodNeedsReadAccess(method string) bool {
	switch method {
	case "search", "search_count", "search_read", "web_search_read",
		"read", "web_read", "read_group", "name_get", "name_search":
		return true
	}
	return false
}

func executeModelCall(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recompute *computed.RecomputeManager, constraints *constraint.Validator, call modelCall) (interface{}, error) {
	model, exists := reg.Get(call.Model)
	if !exists {
		return nil, operations.ErrModelNotFound{Model: call.Model}
	}
	table := model.Table()

	// name_get/name_search report the record's name; project it through the
	// model's rec_name so a model without a name column (the reference falls
	// back to the id) does not request an undeclared field, now that Read
	// refuses one.
	nameFields := []string{"id"}
	if recName := recordNameField(model); recName != "" {
		nameFields = []string{recName}
	}

	// The record-returning methods need the caller's read ACL on the model.
	// REST handlers check this before calling the ORM, but the JSON-RPC
	// dispatcher never did, so a non-superuser could read or search any model
	// regardless of ir.model.access. The reference raises AccessError here.
	if modelMethodNeedsReadAccess(call.Method) {
		if err := operations.RequireModelAccess(ctx, call.Model, security.PermRead); err != nil {
			return nil, err
		}
	}

	switch call.Method {
	case "search":
		domain, err := domainArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		return operations.Search(ctx, dbPool, call.Model, table, domain, intKeyword(call.Kwargs, "limit"), intKeyword(call.Kwargs, "offset"), stringKeyword(call.Kwargs, "order"))
	case "exists":
		// Odoo's exists(ids) filters the ids down to those whose records are
		// still there, preserving the caller's order: exists([live, deleted])
		// answers [live], and an all-missing or empty list answers [].
		ids, err := idsArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		return operations.ExistingIDs(ctx, dbPool, table, ids)
	case "search_count":
		domain, err := domainArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		return operations.Count(ctx, dbPool, call.Model, table, domain)
	case "search_read", "web_search_read":
		domain, err := domainArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		ids, err := operations.Search(ctx, dbPool, call.Model, table, domain, intKeyword(call.Kwargs, "limit"), intKeyword(call.Kwargs, "offset"), stringKeyword(call.Kwargs, "order"))
		if err != nil {
			return nil, err
		}
		// Odoo calls search_read(domain, fields) with the field list as the
		// second positional argument, and optionally as a `fields` kwarg.
		// Reading only the kwarg meant the reference's own call shape returned
		// every column instead of the requested ones.
		records, err := operations.Read(ctx, dbPool, reg, call.Model, table, ids, requestedFields(call, 1))
		if err != nil {
			return nil, err
		}
		formatWireFields(reg, model, records)
		if err := formatRelationalFields(ctx, dbPool, reg, model, records); err != nil {
			return nil, err
		}
		return records, nil
	case "read", "web_read":
		ids, err := idsArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		records, err := operations.Read(ctx, dbPool, reg, call.Model, table, ids, requestedFields(call, 1))
		if err != nil {
			return nil, err
		}
		if err := operations.RequireReadable(ctx, dbPool, call.Model, table, ids, records); err != nil {
			return nil, err
		}
		formatWireFields(reg, model, records)
		if err := formatRelationalFields(ctx, dbPool, reg, model, records); err != nil {
			return nil, err
		}
		return records, nil
	case "create":
		values, err := mapArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		applyContextDefaults(model, contextDefaults(call.Kwargs), values)
		normalizeWireWriteValues(model, values)
		normalizeEmptyWriteValues(model, values)
		normalizeMany2oneWriteValues(model, values)
		return operations.Create(ctx, dbPool, reg, recompute, constraints, call.Model, table, values)
	case "write":
		ids, err := idsArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		values, err := mapArgument(call.Args, 1)
		if err != nil {
			return nil, err
		}
		normalizeWireWriteValues(model, values)
		normalizeEmptyWriteValues(model, values)
		normalizeMany2oneWriteValues(model, values)
		if err := operations.Write(ctx, dbPool, reg, recompute, constraints, call.Model, table, ids, values); err != nil {
			return nil, err
		}
		return true, nil
	case "unlink":
		ids, err := idsArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		if err := operations.Unlink(ctx, dbPool, reg, recompute, call.Model, table, ids); err != nil {
			return nil, err
		}
		return true, nil
	case "name_get":
		ids, err := idsArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		rows, err := operations.Read(ctx, dbPool, reg, call.Model, table, ids, nameFields)
		if err != nil {
			return nil, err
		}
		result := make([][]interface{}, 0, len(rows))
		for _, row := range rows {
			result = append(result, []interface{}{rowID(row), fmt.Sprint(row["name"])})
		}
		return result, nil
	case "name_search":
		name := ""
		if len(call.Args) > 0 {
			name, _ = call.Args[0].(string)
		}
		domain, err := domainArgument(call.Args, 1)
		if err != nil {
			return nil, err
		}
		// Resolve the display-name field through the same recordNameField the
		// name_create case and the nameFields projection use, instead of
		// hardcoding "name". A model whose registry declares neither name nor
		// x_name has no column to filter or order by, so querying it leaked
		// "column \"name\" does not exist (SQLSTATE 42703)" to the RPC client.
		recName := recordNameField(model)
		if name != "" {
			if recName == "" {
				// The caller asked for records whose display name matches name,
				// but this model has no display-name field, so nothing can
				// match. Answer an empty list rather than dropping the filter
				// and returning every row (which would silently ignore the
				// caller's query); the reference likewise answers [] for a
				// non-matching name on this model.
				return [][]interface{}{}, nil
			}
			domain = append(domain, []interface{}{recName, "ilike", name})
		}
		order := ""
		if recName != "" {
			order = recName + " ASC"
		}
		limit := intKeyword(call.Kwargs, "limit")
		ids, err := operations.Search(ctx, dbPool, call.Model, table, domain, limit, 0, order)
		if err != nil {
			return nil, err
		}
		rows, err := operations.Read(ctx, dbPool, reg, call.Model, table, ids, nameFields)
		if err != nil {
			return nil, err
		}
		result := make([][]interface{}, 0, len(rows))
		for _, row := range rows {
			// A model with no display-name field labels every pair false, as
			// the reference's name_get does, instead of the "<nil>" that
			// fmt.Sprint(row["name"]) produced for the absent column.
			var label interface{} = false
			if recName != "" {
				label = fmt.Sprint(row[recName])
			}
			result = append(result, []interface{}{rowID(row), label})
		}
		return result, nil
	case "name_create":
		// Odoo's name_create(name) is the minimal create behind every many2one
		// "Create" dialog: it writes only the record's display-name field and
		// returns (id, display_name). A model with no name field (Odoo's
		// _rec_name, with the x_name fallback for UI-created models) answers
		// false instead of raising or creating anything.
		if len(call.Args) == 0 {
			return nil, fmt.Errorf("name_create expects a record name")
		}
		name, ok := call.Args[0].(string)
		if !ok {
			return nil, fmt.Errorf("name_create expects a string name")
		}
		recName := recordNameField(model)
		if recName == "" {
			return false, nil
		}
		// A model may override the generic single-field write. Odoo's
		// res.partner.name_create, for example, parses "Name <email@example.com>"
		// and populates both name and email; the hook returns the full value map
		// so model-specific fields are set at create time.
		values := map[string]interface{}{recName: name}
		if handler := model.NameCreate(); handler != nil {
			if overridden := handler(name); overridden != nil {
				values = overridden
			}
		}
		id, err := operations.Create(ctx, dbPool, reg, recompute, constraints, call.Model, table, values)
		if err != nil {
			return nil, err
		}
		// Prefer the computed display_name (Odoo's _compute_display_name can
		// differ from the raw name, e.g. product templates prepend the
		// reference), but fall back to the name we just wrote for models that
		// do not register one.
		displayName := name
		if value, present := values[recName]; present {
			if text, ok := value.(string); ok && text != "" {
				displayName = text
			}
		}
		rows, err := operations.Read(ctx, dbPool, reg, call.Model, table, []int64{id}, []string{recName, "display_name"})
		if err != nil {
			return nil, err
		}
		if len(rows) == 1 {
			if value, present := rows[0]["display_name"]; present && value != nil {
				displayName = fmt.Sprint(value)
			} else if value, present := rows[0][recName]; present && value != nil {
				displayName = fmt.Sprint(value)
			}
		}
		return []interface{}{id, displayName}, nil
	case "fields_get":
		fields := map[string]interface{}{}
		modelFields := model.Fields()
		requested := requestedFields(call, 0)
		for fieldName, field := range modelFields {
			if len(requested) > 0 && !containsString(requested, fieldName) {
				continue
			}
			entry := map[string]interface{}{
				"type": field.Type(), "string": field.Description(),
				"required": field.Required(), "readonly": field.Readonly(),
				"store": field.Store(), "relation": field.Relation(), "help": field.Help(),
			}
			// depends and company_dependent are present on every field in the
			// reference. depends must be an allocated empty slice: a nil slice
			// marshals to null, a different value to a client. translate is
			// present only on char, html and text, false when not translatable.
			depends := make([]string, 0, len(field.Depends()))
			depends = append(depends, field.Depends()...)
			entry["depends"] = depends
			entry["company_dependent"] = field.OrganisationDependent()
			switch field.Type() {
			case "char", "html", "text":
				entry["translate"] = field.Translate()
			}
			// A field the registry records as delegated (_inherits) is stored
			// on the parent record, and the reference reports the parent path
			// as `related` (res.users.name -> partner_id.name). Only fields the
			// registry actually delegates get the key, so a field godo stores
			// itself is left alone rather than faking a related path.
			if parent, delegated := model.DelegatedParent(fieldName); delegated {
				if delegateField := model.Inherits()[parent]; delegateField != "" {
					entry["related"] = delegateField + "." + fieldName
				}
			}
			// A one2many's inverse many2one is known when the field declares it
			// (sale.order.order_line -> order_id). The reference names this key
			// `relation_field`, so godo emits that for parity and mirrors the
			// same value under `inverse`, the name this capability's criterion
			// uses. A one2many without a declared inverse is left alone rather
			// than guessed from the field name.
			if field.Type() == "one2many" {
				if inverse := field.RelationField(); inverse != "" {
					entry["relation_field"] = inverse
					entry["inverse"] = inverse
				}
			}
			// Odoo returns a selection field's legal values as [value, label]
			// pairs so a client can render a dropdown and validate input.
			if options := field.Selection(); len(options) > 0 {
				pairs := make([]interface{}, 0, len(options))
				for _, option := range options {
					pairs = append(pairs, []interface{}{option.Value, option.Label})
				}
				entry["selection"] = pairs
			}
			fields[fieldName] = entry
		}
		return fields, nil
	case "default_get":
		requested := requestedFields(call, 0)
		if len(requested) == 0 {
			return map[string]interface{}{}, nil
		}
		defaults := defaultGetValues(ctx, dbPool, table, requested, call.Kwargs)
		// The model's _default_* stand-ins (res.users.company_id ->
		// env.company) answer default_get too, not only an onchange
		// first_call; a column or context default still wins.
		for name, value := range operations.ModelDefaultValues(ctx, dbPool, call.Model, requested) {
			if _, set := defaults[name]; !set && containsString(requested, name) {
				defaults[name] = value
			}
		}
		// Context-aware defaults (account.payment.register's _default_payment_date
		// reads active_model/active_ids) fill only what the static defaults left.
		for name, value := range operations.ModelContextDefaultValues(ctx, dbPool, call.Model, requested, call.Kwargs) {
			if _, set := defaults[name]; !set && containsString(requested, name) {
				defaults[name] = value
			}
		}
		return defaults, nil
	case "onchange":
		// Odoo-compatible envelope. A registered model hook may compute
		// transient values/domains/warnings; absent a hook values are preserved.
		values := map[string]interface{}{}
		if len(call.Args) > 1 {
			parsed, err := mapArgument(call.Args, 1)
			if err != nil {
				return nil, err
			}
			values = parsed
		}
		var changed []string
		if len(call.Args) > 2 {
			changed = stringSlice(call.Args[2])
		}
		spec := onchangeFieldsSpec(call.Args)
		// Odoo's first_call -- onchange(ids=[], values={}, field_names=[],
		// fields_spec) -- answers every field in fields_spec, filling the ones
		// the caller did not set from default_get's values (or the field's
		// empty form). The reference's field_names is empty here yet its answer
		// is not: a new form arrives with the field's default already in it.
		firstCall := len(changed) == 0
		if firstCall && spec != nil {
			fillOnchangeDefaults(ctx, dbPool, reg, model, table, values, spec, call.Kwargs)
		}
		var updated map[string]interface{}
		var warning interface{}
		if model.Onchange() != nil {
			var err error
			// Odoo 18's onchange answers with "value" and, only when a hook
			// raised one, "warning"; there is no "domain" key (it was removed
			// after Odoo 16). The handler still returns domains for other
			// callers, so discard it here instead of widening the JSON-RPC
			// contract past the reference.
			updated, _, warning, err = model.Onchange()(ctx, values, changed, call.Kwargs)
			if err != nil {
				return nil, err
			}
		} else {
			updated = values
		}
		if updated == nil {
			updated = values
		}
		// Odoo's onchange(ids, values, field_names, fields_spec) trims the
		// answer to the caller's fields_spec: a change to a field the form did
		// not ask about is not returned. The reference answers {} when the
		// changed field is outside the spec, which is what res.users' login->
		// email onchange must reproduce.
		if spec != nil {
			updated = filterOnchangeFields(model, updated, spec)
		}
		if firstCall && spec != nil {
			// The model hook only returns what it computed. The reference's
			// first_call answer carries every requested field, so re-add the
			// defaults the caller left out.
			for field := range spec {
				if _, present := updated[field]; present {
					continue
				}
				if value, ok := values[field]; ok {
					updated[field] = value
				}
			}
		}
		formatOnchangeValues(ctx, dbPool, reg, model, updated, spec)
		envelope := map[string]interface{}{"value": updated}
		if warning != nil {
			envelope["warning"] = warning
		}
		return envelope, nil
	case "copy":
		// Odoo's contract is copy(id) with a bare integer, e.g.
		// execute_kw(..., "copy", [42]). A single-element list is accepted too
		// so existing callers keep working.
		sourceID, err := singleIDArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		ids := []int64{sourceID}
		rows, err := operations.Read(ctx, dbPool, reg, call.Model, table, ids, nil)
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 {
			return nil, fmt.Errorf("source record %d not found", ids[0])
		}
		// Only real stored columns can be written back. Reading with no field
		// list returns computed and relational fields too, and feeding those
		// into the insert failed with `column "display_name" does not exist`,
		// which made copy unusable on any model carrying a computed field.
		values := copyableValues(model, rows[0])
		overrides := map[string]interface{}{}
		if len(call.Args) > 1 {
			parsed, ok := call.Args[1].(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("copy defaults must be an object")
			}
			overrides = parsed
		}
		// Odoo runs the model's copy_data override (res.users renames the
		// copy's login and name) before merging the caller's defaults, so an
		// explicit default always wins.
		if model != nil {
			if copyData := model.CopyData(); copyData != nil {
				copyData(values, overrides)
			}
		}
		for key, value := range overrides {
			values[key] = value
		}
		return operations.Create(ctx, dbPool, reg, recompute, constraints, call.Model, table, values)
	case "read_group":
		domain, err := domainArgument(call.Args, 0)
		if err != nil {
			return nil, err
		}
		fields := []string{}
		if len(call.Args) > 1 {
			fields = stringSlice(call.Args[1])
		}
		groupBy := []string{}
		if len(call.Args) > 2 {
			groupBy = stringSlice(call.Args[2])
		}
		aggregates := make(map[string]string)
		for _, spec := range fields {
			parts := strings.SplitN(spec, ":", 2)
			if len(parts) == 2 {
				aggregates[parts[0]] = strings.ToUpper(parts[1])
			}
		}
		rows, _, err := operations.ReadGroup(ctx, dbPool, call.Model, table, domain, groupBy, aggregates, stringKeyword(call.Kwargs, "orderby"), intKeyword(call.Kwargs, "limit"), intKeyword(call.Kwargs, "offset"))
		if err != nil {
			return nil, err
		}
		formatReadGroupWireFields(reg, model, rows)
		return rows, nil
	case "check_access_rights":
		operation := "read"
		if len(call.Args) > 0 {
			if value, ok := call.Args[0].(string); ok && value != "" {
				operation = value
			}
		}
		if security.IsSuperuser(ctx) {
			return true, nil
		}
		service, ok := security.FromContext(ctx)
		if !ok {
			return false, nil
		}
		userID, _ := security.GetUserID(ctx)
		perm := security.PermRead
		switch operation {
		case "write":
			perm = security.PermWrite
		case "create":
			perm = security.PermCreate
		case "unlink", "delete":
			perm = security.PermUnlink
		case "read":
		default:
			return false, fmt.Errorf("unsupported access operation %q", operation)
		}
		return service.CheckAccess(ctx, call.Model, perm, userID)
	case "fields_view_get":
		viewType := "form"
		if len(call.Args) > 0 {
			if value, ok := call.Args[0].(string); ok && value != "" {
				viewType = value
			}
		}
		var viewID int64
		var name, arch string
		err := dbPool.QueryRow(ctx, `SELECT id, name, arch FROM ir_ui_view WHERE model=$1 AND type=$2 AND active=true ORDER BY priority, id LIMIT 1`, call.Model, viewType).Scan(&viewID, &name, &arch)
		if err != nil {
			return nil, err
		}
		// Combine the inheritance chain at read time, as the reference's
		// get_views does, so the parent view's stored arch stays pristine.
		arch, err = modules.CombinedArch(ctx, dbPool, int(viewID))
		if err != nil {
			return nil, err
		}
		metadata, _ := executeModelCall(ctx, dbPool, reg, recompute, constraints, modelCall{Model: call.Model, Method: "fields_get", Args: []interface{}{}})
		return map[string]interface{}{"view_id": viewID, "name": name, "model": call.Model, "type": viewType, "arch": arch, "fields": metadata}, nil
	case "get_views":
		views := make([]interface{}, 0)
		if len(call.Args) > 0 {
			if value, ok := call.Args[0].([]interface{}); ok {
				views = value
			}
		}
		result := map[string]interface{}{"fields_views": map[string]interface{}{}, "models": map[string]interface{}{}}
		fieldsViews := result["fields_views"].(map[string]interface{})
		// An entry of the form [id, type] names the view to compile; the
		// reference serves that view and its inheriting children, so godo must
		// not fall back to the model's default view when an id is given. An
		// entry with no id keeps the priority-ordered default it always had.
		for _, item := range views {
			viewType := "form"
			var requestedID int64
			if pair, ok := item.([]interface{}); ok && len(pair) > 1 {
				if value, ok := pair[1].(string); ok && value != "" {
					viewType = value
				}
				requestedID = numericID(pair[0])
			} else if value, ok := item.(string); ok && value != "" {
				viewType = value
			}
			var view interface{}
			var err error
			if requestedID > 0 {
				view, err = fieldsViewByID(ctx, dbPool, reg, recompute, constraints, call.Model, requestedID)
			} else {
				view, err = executeModelCall(ctx, dbPool, reg, recompute, constraints, modelCall{Model: call.Model, Method: "fields_view_get", Args: []interface{}{viewType}})
			}
			if err != nil {
				return nil, err
			}
			fieldsViews[viewType] = view
		}
		metadata, _ := executeModelCall(ctx, dbPool, reg, recompute, constraints, modelCall{Model: call.Model, Method: "fields_get", Args: []interface{}{}})
		result["models"].(map[string]interface{})[call.Model] = metadata
		return result, nil
	default:
		ids := []int64{}
		methodArgs := call.Args
		if len(call.Args) > 0 {
			if parsed, err := toIDs(call.Args[0]); err == nil {
				ids = parsed
				methodArgs = call.Args[1:]
			}
		}
		return operations.Call(ctx, dbPool, reg, call.Model, call.Method, ids, methodArgs, call.Kwargs)
	}
}

// numericID reduces a JSON-RPC view id to an int64. Wire numbers arrive as
// float64; an id-less entry (false, or a missing lead element) is 0.
func numericID(value interface{}) int64 {
	switch typed := value.(type) {
	case float64:
		return int64(typed)
	case int64:
		return typed
	case int:
		return int64(typed)
	case json.Number:
		if id, err := typed.Int64(); err == nil {
			return id
		}
	}
	return 0
}

// fieldsViewByID compiles the view with the given id and returns the payload
// godo's fields_view_get serves for it. get_views uses it when the caller names
// an explicit view id, so the requested view and its inheriting children are
// served instead of the model's default view (which fields_view_get picks by
// priority, as it must for a request with no id).
func fieldsViewByID(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recompute *computed.RecomputeManager, constraints *constraint.Validator, model string, viewID int64) (interface{}, error) {
	var name, viewType string
	if err := dbPool.QueryRow(ctx, `SELECT name, type FROM ir_ui_view WHERE id=$1 AND active=true`, viewID).Scan(&name, &viewType); err != nil {
		return nil, err
	}
	arch, err := modules.CombinedArch(ctx, dbPool, int(viewID))
	if err != nil {
		return nil, err
	}
	metadata, _ := executeModelCall(ctx, dbPool, reg, recompute, constraints, modelCall{Model: model, Method: "fields_get", Args: []interface{}{}})
	return map[string]interface{}{"view_id": viewID, "name": name, "model": model, "type": viewType, "arch": arch, "fields": metadata}, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// normalizeColumnDefault turns a PostgreSQL column default expression into the
// value default_get answers, as the reference does: a time function becomes the
// current UTC time in the JSON-RPC wire form, and a cast literal becomes its
// value. Returning the expression itself handed a client the text
// "CURRENT_TIMESTAMP" for sale.order.date_order and "'draft'::character
// varying" for a state. An expression it cannot evaluate is returned as is.
func normalizeColumnDefault(raw string, now time.Time) interface{} {
	value := strings.TrimSpace(raw)
	value = strings.Trim(value, "()")
	switch strings.ToLower(value) {
	case "true", "false":
		return strings.ToLower(value) == "true"
	case "current_timestamp", "now", "localtimestamp", "statement_timestamp", "transaction_timestamp":
		return now.UTC().Format(odooDatetimeLayout)
	case "current_date":
		return now.UTC().Format(odooDateLayout)
	}
	if match := castLiteral.FindStringSubmatch(value); match != nil {
		literal := strings.ReplaceAll(match[1], "''", "'")
		if isNumericType(match[2]) {
			if n, err := strconv.ParseInt(literal, 10, 64); err == nil {
				return n
			}
			if f, err := strconv.ParseFloat(literal, 64); err == nil {
				return f
			}
		}
		return literal
	}
	if n, err := strconv.ParseInt(value, 10, 64); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(value, 64); err == nil {
		return f
	}
	return value
}

// castLiteral matches a quoted literal with an optional cast, such as
// 'draft'::character varying or '-1'::integer.
var castLiteral = regexp.MustCompile(`^'((?:[^']|'')*)'(?:::([a-z ]+(?:\(\d+(?:,\s*\d+)?\))?))?$`)

func isNumericType(pgType string) bool {
	switch strings.TrimSpace(strings.SplitN(pgType, "(", 2)[0]) {
	case "integer", "bigint", "smallint", "numeric", "double precision", "real":
		return true
	}
	return false
}

func domainArgument(args []interface{}, index int) (dom.Domain, error) {
	if len(args) <= index || args[index] == nil {
		return dom.Domain{}, nil
	}
	value, ok := args[index].([]interface{})
	if !ok {
		return nil, fmt.Errorf("domain argument must be an array")
	}
	return dom.Domain(value), nil
}

func idsArgument(args []interface{}, index int) ([]int64, error) {
	if len(args) <= index {
		return nil, fmt.Errorf("record IDs argument is required")
	}
	return toIDs(args[index])
}

func toIDs(value interface{}) ([]int64, error) {
	values, ok := value.([]interface{})
	if !ok {
		return nil, fmt.Errorf("record IDs must be an array")
	}
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		switch id := value.(type) {
		case float64:
			ids = append(ids, int64(id))
		case int64:
			ids = append(ids, id)
		case int:
			ids = append(ids, int64(id))
		default:
			return nil, fmt.Errorf("record ID must be numeric, got %T", value)
		}
	}
	return ids, nil
}

func mapArgument(args []interface{}, index int) (map[string]interface{}, error) {
	if len(args) <= index {
		return nil, fmt.Errorf("values argument is required")
	}
	value, ok := args[index].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("values argument must be an object")
	}
	return value, nil
}

// onchangeFieldsSpec reads the fields_spec argument of Odoo's
// onchange(ids, values, field_names, fields_spec). It returns nil when the
// caller did not supply one, in which case Odoo returns every field the
// onchange produced and no filtering happens.
func onchangeFieldsSpec(args []interface{}) map[string]interface{} {
	if len(args) <= 3 {
		return nil
	}
	spec, ok := args[3].(map[string]interface{})
	if !ok {
		return nil
	}
	return spec
}

// filterOnchangeFields trims an onchange result to the caller's fields_spec.
// Odoo only returns a change for a field the form asked about, so a login->
// email onchange whose email is outside the spec answers {}. Keys that are not
// registered fields on the model are kept: they are not part of the model
// contract and Odoo returns arbitrary keys in `value`.
func filterOnchangeFields(model *registry.Model, values map[string]interface{}, spec map[string]interface{}) map[string]interface{} {
	if values == nil {
		return nil
	}
	fields := model.Fields()
	filtered := make(map[string]interface{}, len(values))
	for field, value := range values {
		if _, isRealField := fields[field]; !isRealField {
			filtered[field] = value
			continue
		}
		if _, requested := spec[field]; requested {
			filtered[field] = value
		}
	}
	return filtered
}

// stringSliceArgument reads a positional argument that Odoo passes as a list of
// field names, e.g. execute_kw(..., "default_get", [["name", "active"]]).
// Passing call.Args straight to stringSlice looked at the outer args list,
// whose single element is the field list rather than a string, so it always
// came back empty: default_get then returned {} and fields_get, reading empty
// as "no filter", returned every field instead of the requested ones.
// singleIDArgument reads the source id for copy. Odoo passes a bare integer;
// a single-element list is accepted as well.
func singleIDArgument(args []interface{}, index int) (int64, error) {
	if len(args) <= index {
		return 0, fmt.Errorf("copy expects exactly one source ID")
	}
	switch value := args[index].(type) {
	case float64:
		return int64(value), nil
	case int64:
		return value, nil
	case int:
		return int64(value), nil
	}
	ids, err := idsArgument(args, index)
	if err != nil {
		return 0, err
	}
	if len(ids) != 1 {
		return 0, fmt.Errorf("copy expects exactly one source ID")
	}
	return ids[0], nil
}

// copyableValues keeps only the fields that can be written back to the table:
// stored, non-relational columns, minus the identity and audit columns. A read
// with no field list also yields computed values (display_name) and x2many
// collections, none of which are columns on the record's own table.
func copyableValues(model *registry.Model, row map[string]interface{}) map[string]interface{} {
	values := make(map[string]interface{}, len(row))
	for key, value := range row {
		switch key {
		case "id", "create_date", "write_date":
			continue
		}
		if model != nil {
			field, known := model.Fields()[key]
			if !known {
				continue
			}
			if fieldType := field.Type(); fieldType == "one2many" || fieldType == "many2many" {
				continue
			}
			if field.Compute() != "" && !field.Store() {
				continue
			}
			// Odoo's copy_data copies only fields whose `copy` option is
			// true; res.users.password is copy=False so a copied user must
			// not inherit the source's credential.
			if !field.Copy() {
				continue
			}
		}
		values[key] = value
	}
	return values
}

// requestedFields resolves the caller's field list for one execute_kw call.
//
// Odoo supplies it in three shapes and every handler here used to pick its own
// subset, which produced four separate defects that looked unrelated:
// default_get answered {}, fields_get returned the whole model, read returned
// every column, and search_read ignored a positional list. The shapes are:
//
//	kwargs {"fields": [...]}                     search_read, read
//	positional list at `index`                   default_get/fields_get (0),
//	                                             read/search_read (1)
//	positional spec {"fields": [...]} at `index` web_read
//
// Resolving them in one place means a new handler cannot invent a fifth
// variant: it passes the index its method uses and gets the same answer.
func requestedFields(call modelCall, index int) []string {
	if fields := stringSlice(call.Kwargs["fields"]); len(fields) > 0 {
		return fields
	}
	if len(call.Args) <= index {
		return nil
	}
	if spec, ok := call.Args[index].(map[string]interface{}); ok {
		return stringSlice(spec["fields"])
	}
	return stringSlice(call.Args[index])
}

func stringSliceArgument(args []interface{}, index int) []string {
	if len(args) <= index {
		return nil
	}
	return stringSlice(args[index])
}

func stringSlice(value interface{}) []string {
	values, ok := value.([]interface{})
	if !ok {
		if strings, ok := value.([]string); ok {
			return strings
		}
		return nil
	}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if text, ok := value.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

func intKeyword(kwargs map[string]interface{}, key string) int {
	if value, ok := kwargs[key].(float64); ok {
		return int(value)
	}
	if value, ok := kwargs[key].(int); ok {
		return value
	}
	return 0
}

func stringKeyword(kwargs map[string]interface{}, key string) string {
	value, _ := kwargs[key].(string)
	return value
}

// identityContextKeys are the context entries that describe who the call runs
// as. They are set from the authenticated request, never from the client's
// context: Odoo keeps env.uid, env.company and superuser mode independent of
// the context object a caller sends, so a client cannot escalate by passing
// uid/company/su in context.
var identityContextKeys = map[string]bool{
	"uid": true, "user_id": true, "company": true, "company_id": true, "su": true,
}

// applyCallContext merges a JSON-RPC call's Odoo-style context object into the
// ORM environment. The reference treats that object as the effective
// environment context: active_test=False suspends the implicit archive filter,
// lang selects the translation, tz shifts date rendering, and arbitrary keys
// are visible to model methods. lang and tz also flow through WithLang/WithTz
// because the ORM reads them from the environment's dedicated fields rather
// than the context map. Identity keys are dropped.
func applyCallContext(envObj *env.Environment, kwargs map[string]interface{}) *env.Environment {
	callContext, ok := kwargs["context"].(map[string]interface{})
	if !ok || len(callContext) == 0 {
		return envObj
	}
	merged := make(map[string]interface{}, len(callContext))
	for key, value := range callContext {
		if identityContextKeys[key] {
			continue
		}
		merged[key] = value
	}
	if len(merged) > 0 {
		envObj = envObj.WithContexts(merged)
	}
	if lang, ok := callContext["lang"].(string); ok && lang != "" {
		envObj = envObj.WithLang(lang)
	}
	if tz, ok := callContext["tz"].(string); ok && tz != "" {
		envObj = envObj.WithTz(tz)
	}
	return envObj
}

// contextAllowedCompanyIDs reads context.allowed_company_ids from a call's
// kwargs -- the reference's per-call company read scope. The context is
// free-form on the wire, so entries that are not integers are ignored rather
// than rejected; an absent list yields nil, which leaves the environment's
// single-company fallback in place.
func contextAllowedCompanyIDs(kwargs map[string]interface{}) []int64 {
	callContext, ok := kwargs["context"].(map[string]interface{})
	if !ok {
		return nil
	}
	switch list := callContext["allowed_company_ids"].(type) {
	case []interface{}:
		ids := make([]int64, 0, len(list))
		for _, entry := range list {
			if id, ok := companyIDValue(entry); ok {
				ids = append(ids, id)
			}
		}
		return ids
	case []int64:
		return list
	case []int:
		ids := make([]int64, len(list))
		for i, id := range list {
			ids[i] = int64(id)
		}
		return ids
	}
	return nil
}

func companyIDValue(entry interface{}) (int64, bool) {
	switch value := entry.(type) {
	case float64:
		return int64(value), true
	case float32:
		return int64(value), true
	case int:
		return int64(value), true
	case int64:
		return value, true
	case int32:
		return int64(value), true
	case json.Number:
		if id, err := value.Int64(); err == nil {
			return id, true
		}
	case string:
		if id, err := strconv.ParseInt(value, 10, 64); err == nil {
			return id, true
		}
	}
	return 0, false
}

// contextDefaults returns the default_<field> entries of a call's context
// keyed by field name. Odoo reads them in default_get and applies them in
// create to every field the values leave out; this is how an action opens a
// form pre-filled, for example the quotation crm.lead.action_new_quotation
// opens carries default_partner_id.
func contextDefaults(kwargs map[string]interface{}) map[string]interface{} {
	context, _ := kwargs["context"].(map[string]interface{})
	defaults := map[string]interface{}{}
	for key, value := range context {
		if field, ok := strings.CutPrefix(key, "default_"); ok && field != "" {
			defaults[field] = value
		}
	}
	return defaults
}

// defaultGetValues resolves default_get for one model: each requested field's
// PostgreSQL column default, with a default_<field> context entry winning over
// it. Odoo's onchange first_call fills a missing fields_spec field from the
// same values, so the two handlers share this.
func defaultGetValues(ctx context.Context, dbPool *db.Pool, table string, requested []string, kwargs map[string]interface{}) map[string]interface{} {
	defaults := make(map[string]interface{})
	if dbPool != nil {
		for _, fieldName := range requested {
			var raw *string
			err := dbPool.QueryRow(ctx, `SELECT column_default FROM information_schema.columns WHERE table_schema='public' AND table_name=$1 AND column_name=$2`, table, fieldName).Scan(&raw)
			if err != nil || raw == nil {
				continue
			}
			defaults[fieldName] = normalizeColumnDefault(*raw, time.Now())
		}
	}
	for fieldName, value := range contextDefaults(kwargs) {
		if containsString(requested, fieldName) {
			defaults[fieldName] = value
		}
	}
	return defaults
}

// fillOnchangeDefaults answers the fields of an onchange first_call the caller
// did not set. The reference fills them from default_get; and a model's
// _default_* methods add fields with no column default (res.users.company_id ->
// env.company). When nothing defaults a field it stores False, which the wire
// formatter later renders per field type (False, 0 or []).
func fillOnchangeDefaults(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model *registry.Model, table string, values, spec, kwargs map[string]interface{}) {
	if model == nil {
		return
	}
	fields := model.Fields()
	requested := make([]string, 0, len(spec))
	for name := range spec {
		requested = append(requested, name)
	}
	defaults := defaultGetValues(ctx, dbPool, table, requested, kwargs)
	// A model default never overrides a default_get value: an explicit
	// default_<field> context entry and a column default both win, as they do
	// in the reference.
	for name, value := range operations.ModelDefaultValues(ctx, dbPool, model.Name(), requested) {
		if !containsString(requested, name) {
			continue
		}
		if _, set := defaults[name]; !set {
			defaults[name] = value
		}
	}
	for name, value := range operations.ModelContextDefaultValues(ctx, dbPool, model.Name(), requested, kwargs) {
		if !containsString(requested, name) {
			continue
		}
		if _, set := defaults[name]; !set {
			defaults[name] = value
		}
	}
	for name := range spec {
		if _, given := values[name]; given {
			continue
		}
		if value, ok := defaults[name]; ok {
			values[name] = value
			continue
		}
		if field, ok := fields[name]; ok {
			values[name] = emptyWireValue(field.Type())
			continue
		}
		// The reference answers a fields_spec field it defaults to nothing as
		// False even when godo does not model the field at all (res.partner
		// country_id). godo cannot know an unregistered field's type, so it
		// answers the wire's empty many2one form.
		values[name] = false
	}
}

// applyContextDefaults fills values from context defaults for registered
// fields the caller did not set. A false default sets nothing, as an empty
// value leaves the field to its own default in the reference.
func applyContextDefaults(model *registry.Model, defaults, values map[string]interface{}) {
	if model == nil {
		return
	}
	fields := model.Fields()
	for name, value := range defaults {
		if _, registered := fields[name]; !registered {
			continue
		}
		if _, given := values[name]; given || value == false || value == nil {
			continue
		}
		values[name] = value
	}
}
