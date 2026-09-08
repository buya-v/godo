package compatdiff

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

type fakeHTTPClient func(*http.Request) (*http.Response, error)

func (client fakeHTTPClient) Do(request *http.Request) (*http.Response, error) {
	return client(request)
}

func jsonResponse(status int, value interface{}) *http.Response {
	body, _ := json.Marshal(value)
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(bytes.NewReader(body)),
	}
}

func TestGodoAdapterLoginAndModelRequest(t *testing.T) {
	client := fakeHTTPClient(func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/auth/login":
			return jsonResponse(http.StatusOK, map[string]interface{}{"token": "test-token", "user_id": 7}), nil
		case "/api/v1/res.partner/search_read":
			if request.Header.Get("Authorization") != "Bearer test-token" {
				return jsonResponse(http.StatusUnauthorized, map[string]interface{}{"error": "missing token"}), nil
			}
			return jsonResponse(http.StatusOK, map[string]interface{}{"records": []interface{}{map[string]interface{}{"name": "Ada"}}}), nil
		default:
			return jsonResponse(http.StatusNotFound, map[string]interface{}{"error": "not found"}), nil
		}
	})

	adapter := GodoAdapter{BaseURL: "http://godo.test", Client: client}
	login, err := adapter.Login(context.Background(), "admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if login.UserID != 7 || adapter.Token != "test-token" {
		t.Fatalf("unexpected login response: %#v", login)
	}

	var result map[string]interface{}
	if err := adapter.ModelRequest(context.Background(), http.MethodPost, "/api/v1/res.partner/search_read", map[string]interface{}{}, &result); err != nil {
		t.Fatal(err)
	}
	if len(result["records"].([]interface{})) != 1 {
		t.Fatalf("unexpected search result: %#v", result)
	}
}

func TestGodoAdapterRejectsNonModelPath(t *testing.T) {
	adapter := GodoAdapter{BaseURL: "http://example.invalid"}
	if err := adapter.ModelRequest(context.Background(), http.MethodGet, "/health", nil, nil); err == nil {
		t.Fatal("expected model path validation error")
	}
}

func TestOdooAdapterAuthenticateAndExecuteKW(t *testing.T) {
	client := fakeHTTPClient(func(request *http.Request) (*http.Response, error) {
		var call rpcRequest
		if err := json.NewDecoder(request.Body).Decode(&call); err != nil {
			t.Fatal(err)
		}
		params := call.Params.(map[string]interface{})
		if params["service"] == "common" {
			return jsonResponse(http.StatusOK, map[string]interface{}{"jsonrpc": "2.0", "id": call.ID, "result": 5}), nil
		}
		return jsonResponse(http.StatusOK, map[string]interface{}{
			"jsonrpc": "2.0", "id": call.ID,
			"result": []interface{}{map[string]interface{}{"id": 3, "name": "Ada"}},
		}), nil
	})

	adapter := OdooAdapter{BaseURL: "http://odoo.test", DB: "odoo", Client: client}
	uid, err := adapter.Authenticate(context.Background(), "admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if uid != 5 {
		t.Fatalf("unexpected uid: %d", uid)
	}
	var records []map[string]interface{}
	if err := adapter.ExecuteKW(context.Background(), "res.partner", "search_read", []interface{}{[]interface{}{}}, map[string]interface{}{"fields": []string{"name"}}, &records); err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0]["name"] != "Ada" {
		t.Fatalf("unexpected records: %#v", records)
	}
}

func TestOdooAdapterReportsRPCError(t *testing.T) {
	client := fakeHTTPClient(func(request *http.Request) (*http.Response, error) {
		var call rpcRequest
		_ = json.NewDecoder(request.Body).Decode(&call)
		return jsonResponse(http.StatusOK, map[string]interface{}{
			"jsonrpc": "2.0", "id": call.ID,
			"error": map[string]interface{}{"code": 100, "message": "Access denied"},
		}), nil
	})

	adapter := OdooAdapter{BaseURL: "http://odoo.test", DB: "odoo", UID: 2, APIKey: "key", Client: client}
	if err := adapter.ExecuteKW(context.Background(), "res.partner", "read", nil, nil, &[]interface{}{}); err == nil {
		t.Fatal("expected RPC error")
	}
}
