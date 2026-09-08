package compatdiff

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
)

// HTTPClient is implemented by http.Client and permits deterministic adapter tests.
type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

// GodoAdapter calls godo's supported REST model API.
type GodoAdapter struct {
	BaseURL string
	Token   string
	Client  HTTPClient
}

// OdooAdapter calls Odoo's external JSON-RPC services.
type OdooAdapter struct {
	BaseURL string
	DB      string
	UID     int64
	APIKey  string
	Client  HTTPClient
	nextID  atomic.Int64
}

// GodoLoginResponse contains the authentication fields needed by the adapter.
type GodoLoginResponse struct {
	Token  string `json:"token"`
	UserID int64  `json:"user_id"`
}

type rpcRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params"`
	ID      int64       `json:"id"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
	ID     int64           `json:"id"`
}

type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// Login authenticates a godo user and stores the returned bearer token.
func (adapter *GodoAdapter) Login(ctx context.Context, login, password string) (GodoLoginResponse, error) {
	var response GodoLoginResponse
	err := adapter.doJSON(ctx, http.MethodPost, "/auth/login", map[string]interface{}{
		"login": login, "password": password,
	}, &response)
	if err != nil {
		return GodoLoginResponse{}, err
	}
	if response.Token == "" {
		return GodoLoginResponse{}, fmt.Errorf("godo login response did not include a token")
	}
	adapter.Token = response.Token
	return response, nil
}

// ModelRequest invokes a godo model REST endpoint and decodes its response.
func (adapter *GodoAdapter) ModelRequest(ctx context.Context, method, path string, body, result interface{}) error {
	if !strings.HasPrefix(path, "/api/v1/") {
		return fmt.Errorf("godo model path must start with /api/v1/")
	}
	return adapter.doJSON(ctx, method, path, body, result)
}

func (adapter *GodoAdapter) doJSON(ctx context.Context, method, path string, body, result interface{}) error {
	client := adapter.Client
	if client == nil {
		client = http.DefaultClient
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode godo request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(adapter.BaseURL, "/")+path, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create godo request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if adapter.Token != "" {
		request.Header.Set("Authorization", "Bearer "+adapter.Token)
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("call godo: %w", err)
	}
	defer response.Body.Close()
	return decodeHTTPResponse("godo", response, result)
}

// Authenticate logs into the Odoo common service and stores the user ID.
func (adapter *OdooAdapter) Authenticate(ctx context.Context, login, password string) (int64, error) {
	var uid int64
	err := adapter.call(ctx, map[string]interface{}{
		"service": "common",
		"method":  "authenticate",
		"args":    []interface{}{adapter.DB, login, password, map[string]interface{}{}},
	}, &uid)
	if err != nil {
		return 0, err
	}
	if uid == 0 {
		return 0, fmt.Errorf("Odoo authentication was rejected")
	}
	adapter.UID = uid
	adapter.APIKey = password
	return uid, nil
}

// ExecuteKW invokes a model method through Odoo's object service.
func (adapter *OdooAdapter) ExecuteKW(ctx context.Context, model, method string, args []interface{}, kwargs map[string]interface{}, result interface{}) error {
	if adapter.UID == 0 {
		return fmt.Errorf("Odoo adapter is not authenticated")
	}
	if kwargs == nil {
		kwargs = map[string]interface{}{}
	}
	return adapter.call(ctx, map[string]interface{}{
		"service": "object",
		"method":  "execute_kw",
		"args": []interface{}{
			adapter.DB, adapter.UID, adapter.APIKey, model, method, args, kwargs,
		},
	}, result)
}

func (adapter *OdooAdapter) call(ctx context.Context, params interface{}, result interface{}) error {
	client := adapter.Client
	if client == nil {
		client = http.DefaultClient
	}
	id := adapter.nextID.Add(1)
	payload, err := json.Marshal(rpcRequest{JSONRPC: "2.0", Method: "call", Params: params, ID: id})
	if err != nil {
		return fmt.Errorf("encode Odoo RPC request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(adapter.BaseURL, "/")+"/jsonrpc", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create Odoo RPC request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("call Odoo: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("Odoo returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(data)))
	}
	var envelope rpcResponse
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("decode Odoo RPC response: %w", err)
	}
	if envelope.ID != id {
		return fmt.Errorf("Odoo RPC response ID mismatch: expected %d, got %d", id, envelope.ID)
	}
	if envelope.Error != nil {
		return fmt.Errorf("Odoo RPC error %d: %s", envelope.Error.Code, envelope.Error.Message)
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(envelope.Result, result); err != nil {
		return fmt.Errorf("decode Odoo RPC result: %w", err)
	}
	return nil
}

func decodeHTTPResponse(system string, response *http.Response, result interface{}) error {
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("%s returned HTTP %d: %s", system, response.StatusCode, strings.TrimSpace(string(data)))
	}
	if result == nil || response.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(result); err != nil {
		return fmt.Errorf("decode %s response: %w", system, err)
	}
	return nil
}
