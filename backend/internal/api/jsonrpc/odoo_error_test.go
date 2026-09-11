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
	"github.com/gin-gonic/gin"
)

func TestRPCErrorEnvelopeClassifiesMissingRecords(t *testing.T) {
	err := &operations.MissingRecordsError{Model: "res.partner", IDs: []int64{999999}}

	code, message, data := rpcErrorEnvelope(err)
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
	if names := payload["message"]; !strings.Contains(fmt.Sprint(names), "999999") {
		t.Errorf("expected the missing id in the message, got %v", names)
	}
}

func TestRPCErrorEnvelopeReportsClassifiedErrorClass(t *testing.T) {
	// Wrapped, as the router does, to prove the class survives wrapping.
	err := fmt.Errorf("search failed: %w", &operations.ClassifiedError{Class: operations.OdooValueError, Message: "not stored"})

	code, message, data := rpcErrorEnvelope(err)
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
	code, message, data := rpcErrorEnvelope(fmt.Errorf("boom"))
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
