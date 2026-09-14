package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRPCErrorEnvelopeClassifiesMissingRecords(t *testing.T) {
	err := &operations.MissingRecordsError{Model: "res.partner", IDs: []int64{999999}}
	ctx := security.WithUserID(context.Background(), 2)

	code, message, data := rpcErrorEnvelope(ctx, err, nil)
	if code != 200 {
		t.Errorf("expected Odoo domain-error code 200, got %d", code)
	}
	if message != "Odoo Server Error" {
		t.Errorf("expected message %q, got %q", "Odoo Server Error", message)
	}

	payload, ok := data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected an exception payload object, got %T", data)
	}
	if name := payload["name"]; name != "odoo.exceptions.MissingError" {
		t.Errorf("expected exception class odoo.exceptions.MissingError, got %v", name)
	}
	want := "Record does not exist or has been deleted.\n(Record: res.partner(999999,), User: 2)"
	if payload["message"] != want {
		t.Errorf("message mismatch:\n got %q\nwant %q", payload["message"], want)
	}
	if args, ok := payload["arguments"].([]string); !ok || len(args) != 1 || args[0] != want {
		t.Errorf("expected arguments to carry the message, got %#v", payload["arguments"])
	}
	// The reference always sets data.debug (its formatted traceback); godo must
	// expose the key too, without a Go stack trace or SQL.
	debug, ok := payload["debug"].(string)
	if !ok || debug == "" {
		t.Fatalf("expected a non-empty string data.debug, got %#v", payload["debug"])
	}
	if !strings.Contains(debug, "odoo.exceptions.MissingError") {
		t.Errorf("expected the class in data.debug, got %q", debug)
	}
	if strings.Contains(debug, "goroutine") || strings.Contains(debug, "SELECT") {
		t.Errorf("data.debug must not leak Go stacks or SQL, got %q", debug)
	}
}

// TestRPCErrorEnvelopeMissingRecordsNamesOnlyMissingIDsAsTuple pins the
// multi-id tuple rendering and that a batch message names only the ids that
// are missing.
func TestRPCErrorEnvelopeMissingRecordsNamesOnlyMissingIDsAsTuple(t *testing.T) {
	err := &operations.MissingRecordsError{Model: "res.partner", IDs: []int64{41, 42}}
	ctx := security.WithUserID(context.Background(), 7)

	_, _, data := rpcErrorEnvelope(ctx, err, nil)
	want := "Record does not exist or has been deleted.\n(Record: res.partner(41, 42), User: 7)"
	if got := data.(map[string]interface{})["message"]; got != want {
		t.Errorf("message mismatch:\n got %q\nwant %q", got, want)
	}
}

func TestRPCErrorEnvelopeReportsClassifiedErrorClass(t *testing.T) {
	// Wrapped, as the router does, to prove the class survives wrapping.
	err := fmt.Errorf("search failed: %w", &operations.ClassifiedError{Class: operations.OdooValueError, Message: "not stored"})

	code, message, data := rpcErrorEnvelope(context.Background(), err, nil)
	if code != 200 || message != "Odoo Server Error" {
		t.Errorf("expected code 200 / %q, got %d / %q", "Odoo Server Error", code, message)
	}
	payload, ok := data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected an exception payload object, got %T", data)
	}
	if payload["name"] != operations.OdooValueError || payload["message"] != "not stored" {
		t.Errorf("expected builtins.ValueError / %q, got %v / %v", "not stored", payload["name"], payload["message"])
	}
}

func TestRPCErrorEnvelopeKeepsGenericServerError(t *testing.T) {
	code, message, data := rpcErrorEnvelope(context.Background(), fmt.Errorf("boom"), nil)
	if code != -32000 {
		t.Errorf("expected generic server-error code -32000, got %d", code)
	}
	if message != "Server error" {
		t.Errorf("expected message %q, got %q", "Server error", message)
	}
	if data != "boom" {
		t.Errorf("expected the raw error string as data, got %v", data)
	}
}

// A missing-record failure has to survive the HTTP handler, not just the
// classifier: an Odoo client reads error.data.name off the wire.
func TestHandleRequestMissingRecordErrorClass(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	server := NewServer()
	server.RegisterContextMethod("test.missing", func(ctx context.Context, params json.RawMessage) (interface{}, error) {
		return nil, &operations.MissingRecordsError{Model: "res.partner", IDs: []int64{999999}}
	})
	engine.POST("/jsonrpc", server.HandleRequest)

	body := []byte(`{"jsonrpc":"2.0","method":"test.missing","params":{},"id":1}`)
	request := httptest.NewRequest(http.MethodPost, "/jsonrpc", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	var response struct {
		Error *struct {
			Code    int                    `json:"code"`
			Message string                 `json:"message"`
			Data    map[string]interface{} `json:"data"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Error == nil {
		t.Fatalf("expected an error response, got %s", recorder.Body.String())
	}
	if response.Error.Code != 200 {
		t.Errorf("expected error.code 200, got %d", response.Error.Code)
	}
	if response.Error.Message != "Odoo Server Error" {
		t.Errorf("expected error.message %q, got %q", "Odoo Server Error", response.Error.Message)
	}
	if name := response.Error.Data["name"]; name != "odoo.exceptions.MissingError" {
		t.Errorf("expected error.data.name odoo.exceptions.MissingError, got %v", name)
	}
}

// integrityRegistry builds the minimal registry the integrity-error mapping
// needs: a Transfer model whose location_dest_id is a many2one, a partner Name
// field and the res.users login. The _sql_constraints messages are registered
// as models.RegisterSQLConstraintMessages does at startup.
func integrityRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	reg := registry.NewRegistry()
	err := reg.Register(registry.NewModel("stock.picking", "stock_picking", "Transfer", "base", map[string]*registry.Field{
		"location_dest_id": registry.NewField("location_dest_id", "many2one", "Destination Location", false, false, true, "stock.location", "", "", "", nil),
	}))
	if err != nil {
		t.Fatalf("register stock.picking: %v", err)
	}
	if err := reg.Register(registry.NewModel("res.partner", "res_partner", "Contact", "base", map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatalf("register res.partner: %v", err)
	}
	reg.RegisterSQLConstraintMessage("res_users_login_key", "You can not have two users with the same login!")
	reg.RegisterSQLConstraintMessage("res_partner_check_name", "Contacts require a name")
	return reg
}

func pgIntegrityError(code, table, constraint, column, message string) error {
	return fmt.Errorf("failed to create record: %w", &pgconn.PgError{
		Code:           code,
		TableName:      table,
		ConstraintName: constraint,
		ColumnName:     column,
		Message:        message,
	})
}

// TestRPCErrorEnvelopeMapsForeignKeyViolation pins the reference's
// ForeignKeyViolation text (odoo/service/model.py _as_validation_error): the
// insert that points at a missing stock.location must become ValidationError
// with the archive wording, the model description and the constraint name, not
// the raw driver message.
func TestRPCErrorEnvelopeMapsForeignKeyViolation(t *testing.T) {
	reg := integrityRegistry(t)
	err := pgIntegrityError("23503", "stock_picking", "stock_picking_location_dest_id_fkey", "location_dest_id",
		`insert or update on table "stock_picking" violates foreign key constraint "stock_picking_location_dest_id_fkey"`)

	code, message, data := rpcErrorEnvelope(context.Background(), err, reg)
	if code != 200 || message != "Odoo Server Error" {
		t.Fatalf("expected code 200 / Odoo Server Error, got %d / %q", code, message)
	}
	payload, ok := data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected an exception payload, got %T", data)
	}
	if payload["name"] != "odoo.exceptions.ValidationError" {
		t.Errorf("expected odoo.exceptions.ValidationError, got %v", payload["name"])
	}
	want := "The operation cannot be completed: another model requires the record being deleted. If possible, archive it instead.\n\n" +
		"Model: Transfer (stock.picking)\nConstraint: stock_picking_location_dest_id_fkey\n"
	if payload["message"] != want {
		t.Errorf("message mismatch:\n got %q\nwant %q", payload["message"], want)
	}
}

// TestRPCErrorEnvelopeMapsNotNullViolation pins the mandatory-field text, which
// is shared with the ORM create/write path (operations.RequiredFieldMessage).
func TestRPCErrorEnvelopeMapsNotNullViolation(t *testing.T) {
	reg := integrityRegistry(t)
	err := pgIntegrityError("23502", "res_partner", "", "name",
		`null value in column "name" of relation "res_partner" violates not-null constraint`)

	code, message, data := rpcErrorEnvelope(context.Background(), err, reg)
	if code != 200 || message != "Odoo Server Error" {
		t.Fatalf("expected code 200 / Odoo Server Error, got %d / %q", code, message)
	}
	payload := data.(map[string]interface{})
	if payload["name"] != "odoo.exceptions.ValidationError" {
		t.Errorf("expected odoo.exceptions.ValidationError, got %v", payload["name"])
	}
	want := "The operation cannot be completed:\n" +
		"- Create/update: a mandatory field is not set.\n" +
		"- Delete: another model requires the record being deleted. If possible, archive it instead.\n" +
		"\nModel: Contact (res.partner)\nField: Name (name)\n"
	if payload["message"] != want {
		t.Errorf("message mismatch:\n got %q\nwant %q", payload["message"], want)
	}
}

// TestRPCErrorEnvelopeMapsRegisteredSQLConstraints pins the unique and check
// violations: the reference wraps the message registered for the constraint in
// registry._sql_constraints in "The operation cannot be completed: %s".
func TestRPCErrorEnvelopeMapsRegisteredSQLConstraints(t *testing.T) {
	reg := integrityRegistry(t)
	cases := []struct {
		code       string
		constraint string
		want       string
	}{
		{"23505", "res_users_login_key", "The operation cannot be completed: You can not have two users with the same login!"},
		{"23514", "res_partner_check_name", "The operation cannot be completed: Contacts require a name"},
	}
	for _, tc := range cases {
		err := pgIntegrityError(tc.code, "res_partner", tc.constraint, "", "some constraint detail")
		code, message, data := rpcErrorEnvelope(context.Background(), err, reg)
		if code != 200 || message != "Odoo Server Error" {
			t.Fatalf("%s: expected code 200 / Odoo Server Error, got %d / %q", tc.code, code, message)
		}
		payload := data.(map[string]interface{})
		if payload["name"] != "odoo.exceptions.ValidationError" {
			t.Errorf("%s: expected ValidationError, got %v", tc.code, payload["name"])
		}
		if payload["message"] != tc.want {
			t.Errorf("%s: message mismatch:\n got %q\nwant %q", tc.code, payload["message"], tc.want)
		}
	}
}

// TestRPCErrorEnvelopeKeepsUnknownIntegrityAsGeneric records the boundary: an
// integrity code the reference does not convert (here a serialization failure),
// a NOT NULL on an unregistered table, and a constraint with no registered
// message keep the generic envelope rather than a guessed ValidationError.
func TestRPCErrorEnvelopeKeepsUnmappedErrorsGeneric(t *testing.T) {
	reg := integrityRegistry(t)
	cases := []error{
		pgIntegrityError("40001", "stock_picking", "", "", "could not serialize access"),
		pgIntegrityError("23502", "unregistered_table", "", "col", "null value"),
	}
	for _, err := range cases {
		code, message, data := rpcErrorEnvelope(context.Background(), err, reg)
		if code != -32000 || message != "Server error" {
			t.Errorf("expected generic -32000 / Server error, got %d / %q", code, message)
		}
		if _, ok := data.(map[string]interface{}); ok {
			t.Errorf("expected a bare string data, got %T", data)
		}
	}
}
