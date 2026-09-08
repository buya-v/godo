package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func setupTestServer() (*Server, *gin.Engine) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	server := NewServer()

	// Register test methods
	server.RegisterMethod("test.echo", func(params json.RawMessage) (interface{}, error) {
		var p map[string]interface{}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return p, nil
	})

	server.RegisterMethod("test.add", func(params json.RawMessage) (interface{}, error) {
		var p struct {
			A int `json:"a"`
			B int `json:"b"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return map[string]interface{}{"result": p.A + p.B}, nil
	})

	server.RegisterMethod("test.error", func(params json.RawMessage) (interface{}, error) {
		return nil, fmt.Errorf("test error: This is a test error")
	})

	// Setup routes
	engine.POST("/jsonrpc", server.HandleRequest)
	engine.POST("/jsonrpc/batch", server.HandleBatch)

	return server, engine
}

func TestContextMethodReceivesRequestContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	server := NewServer()
	type contextKey string
	const key contextKey = "identity"
	server.RegisterContextMethod("context.echo", func(ctx context.Context, params json.RawMessage) (interface{}, error) {
		return ctx.Value(key), nil
	})
	engine.POST("/jsonrpc", func(c *gin.Context) {
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), key, "authenticated"))
		server.HandleRequest(c)
	})

	body := []byte(`{"jsonrpc":"2.0","method":"context.echo","params":{},"id":1}`)
	request := httptest.NewRequest(http.MethodPost, "/jsonrpc", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)

	var decoded Response
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Result != "authenticated" {
		t.Fatalf("context identity was not propagated: %#v", decoded.Result)
	}
}

func TestHandleRequest(t *testing.T) {
	_, engine := setupTestServer()

	// Test valid request
	request := Request{
		JSONRPC: "2.0",
		Method:  "test.echo",
		Params:  json.RawMessage(`{"message": "hello"}`),
		ID:      1,
	}

	body, _ := json.Marshal(request)
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.JSONRPC != "2.0" {
		t.Errorf("Expected jsonrpc '2.0', got '%s'", response.JSONRPC)
	}

	if response.Error != nil {
		t.Errorf("Expected no error, got: %v", response.Error)
	}

	if response.Result == nil {
		t.Error("Expected result in response")
	}

	// JSON unmarshals numbers to float64 when target is interface{}
	if id, ok := response.ID.(float64); !ok || id != 1 {
		t.Errorf("Expected ID 1, got %v (type %T)", response.ID, response.ID)
	}
}

func TestHandleRequestInvalidJSONRPC(t *testing.T) {
	_, engine := setupTestServer()

	// Test invalid jsonrpc version
	request := Request{
		JSONRPC: "1.0",
		Method:  "test.echo",
		Params:  json.RawMessage(`{}`),
		ID:      1,
	}

	body, _ := json.Marshal(request)
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Error == nil {
		t.Error("Expected error for invalid jsonrpc version")
	}

	if response.Error.Code != -32600 {
		t.Errorf("Expected error code -32600, got %d", response.Error.Code)
	}
}

func TestHandleRequestMethodNotFound(t *testing.T) {
	_, engine := setupTestServer()

	// Test non-existent method
	request := Request{
		JSONRPC: "2.0",
		Method:  "test.nonexistent",
		Params:  json.RawMessage(`{}`),
		ID:      1,
	}

	body, _ := json.Marshal(request)
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Error == nil {
		t.Error("Expected error for method not found")
	}

	if response.Error.Code != -32601 {
		t.Errorf("Expected error code -32601, got %d", response.Error.Code)
	}
}

func TestHandleRequestParseError(t *testing.T) {
	_, engine := setupTestServer()

	// Test invalid JSON
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBufferString("invalid json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Error == nil {
		t.Error("Expected error for parse error")
	}

	if response.Error.Code != -32700 {
		t.Errorf("Expected error code -32700, got %d", response.Error.Code)
	}
}

func TestHandleRequestWithParams(t *testing.T) {
	_, engine := setupTestServer()

	// Test method with parameters
	request := Request{
		JSONRPC: "2.0",
		Method:  "test.add",
		Params:  json.RawMessage(`{"a": 5, "b": 3}`),
		ID:      2,
	}

	body, _ := json.Marshal(request)
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Error != nil {
		t.Errorf("Expected no error, got: %v", response.Error)
	}

	result, ok := response.Result.(map[string]interface{})
	if !ok {
		t.Fatal("Expected result to be a map")
	}

	if result["result"].(float64) != 8 {
		t.Errorf("Expected result 8, got %v", result["result"])
	}
}

func TestHandleRequestServerError(t *testing.T) {
	_, engine := setupTestServer()

	// Test method that returns error
	request := Request{
		JSONRPC: "2.0",
		Method:  "test.error",
		Params:  json.RawMessage(`{}`),
		ID:      3,
	}

	body, _ := json.Marshal(request)
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Error == nil {
		t.Error("Expected error from method")
	}

	if response.Error.Code != -32000 {
		t.Errorf("Expected error code -32000, got %d", response.Error.Code)
	}
}

func TestHandleRequestStringID(t *testing.T) {
	_, engine := setupTestServer()

	// Test with string ID
	request := Request{
		JSONRPC: "2.0",
		Method:  "test.echo",
		Params:  json.RawMessage(`{"message": "hello"}`),
		ID:      "test-id",
	}

	body, _ := json.Marshal(request)
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.ID != "test-id" {
		t.Errorf("Expected ID 'test-id', got %v", response.ID)
	}
}

func TestHandleRequestNullID(t *testing.T) {
	_, engine := setupTestServer()

	// Test with null ID (notification)
	request := Request{
		JSONRPC: "2.0",
		Method:  "test.echo",
		Params:  json.RawMessage(`{"message": "hello"}`),
		ID:      nil,
	}

	body, _ := json.Marshal(request)
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// Response should still have null ID
	if response.ID != nil {
		t.Errorf("Expected null ID, got %v", response.ID)
	}
}

func TestHandleBatch(t *testing.T) {
	_, engine := setupTestServer()

	// Test batch request
	requests := []Request{
		{
			JSONRPC: "2.0",
			Method:  "test.echo",
			Params:  json.RawMessage(`{"message": "hello"}`),
			ID:      1,
		},
		{
			JSONRPC: "2.0",
			Method:  "test.add",
			Params:  json.RawMessage(`{"a": 2, "b": 3}`),
			ID:      2,
		},
	}

	body, _ := json.Marshal(requests)
	req := httptest.NewRequest("POST", "/jsonrpc/batch", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var responses []Response
	if err := json.Unmarshal(w.Body.Bytes(), &responses); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if len(responses) != 2 {
		t.Errorf("Expected 2 responses, got %d", len(responses))
	}

	// Check first response
	if responses[0].Error != nil {
		t.Errorf("Expected no error in first response, got: %v", responses[0].Error)
	}

	// Check second response
	if responses[1].Error != nil {
		t.Errorf("Expected no error in second response, got: %v", responses[1].Error)
	}

	result, ok := responses[1].Result.(map[string]interface{})
	if !ok {
		t.Fatal("Expected result to be a map")
	}

	if result["result"].(float64) != 5 {
		t.Errorf("Expected result 5, got %v", result["result"])
	}
}

func TestHandleBatchWithErrors(t *testing.T) {
	_, engine := setupTestServer()

	// Test batch request with some errors
	requests := []Request{
		{
			JSONRPC: "2.0",
			Method:  "test.echo",
			Params:  json.RawMessage(`{"message": "hello"}`),
			ID:      1,
		},
		{
			JSONRPC: "1.0", // Invalid version
			Method:  "test.echo",
			Params:  json.RawMessage(`{}`),
			ID:      2,
		},
		{
			JSONRPC: "2.0",
			Method:  "test.nonexistent", // Method not found
			Params:  json.RawMessage(`{}`),
			ID:      3,
		},
	}

	body, _ := json.Marshal(requests)
	req := httptest.NewRequest("POST", "/jsonrpc/batch", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var responses []Response
	if err := json.Unmarshal(w.Body.Bytes(), &responses); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if len(responses) != 3 {
		t.Errorf("Expected 3 responses, got %d", len(responses))
	}

	// First response should succeed
	if responses[0].Error != nil {
		t.Errorf("Expected no error in first response, got: %v", responses[0].Error)
	}

	// Second response should have error
	if responses[1].Error == nil {
		t.Error("Expected error in second response")
	}

	if responses[1].Error.Code != -32600 {
		t.Errorf("Expected error code -32600, got %d", responses[1].Error.Code)
	}

	// Third response should have error
	if responses[2].Error == nil {
		t.Error("Expected error in third response")
	}

	if responses[2].Error.Code != -32601 {
		t.Errorf("Expected error code -32601, got %d", responses[2].Error.Code)
	}
}

func TestHandleBatchEmpty(t *testing.T) {
	_, engine := setupTestServer()

	// Test empty batch
	requests := []Request{}

	body, _ := json.Marshal(requests)
	req := httptest.NewRequest("POST", "/jsonrpc/batch", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var responses []Response
	if err := json.Unmarshal(w.Body.Bytes(), &responses); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if len(responses) != 0 {
		t.Errorf("Expected 0 responses, got %d", len(responses))
	}
}

func TestHandleBatchParseError(t *testing.T) {
	_, engine := setupTestServer()

	// Test invalid JSON in batch
	req := httptest.NewRequest("POST", "/jsonrpc/batch", bytes.NewBufferString("invalid json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Error == nil {
		t.Error("Expected error for parse error")
	}

	if response.Error.Code != -32700 {
		t.Errorf("Expected error code -32700, got %d", response.Error.Code)
	}
}

func TestRegisterMethod(t *testing.T) {
	server := NewServer()

	// Register a method
	server.RegisterMethod("test.method", func(params json.RawMessage) (interface{}, error) {
		return "success", nil
	})

	// Verify method is registered
	engine := gin.New()
	engine.POST("/jsonrpc", server.HandleRequest)

	request := Request{
		JSONRPC: "2.0",
		Method:  "test.method",
		Params:  json.RawMessage(`{}`),
		ID:      1,
	}

	body, _ := json.Marshal(request)
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Error != nil {
		t.Errorf("Expected no error, got: %v", response.Error)
	}

	if response.Result != "success" {
		t.Errorf("Expected result 'success', got %v", response.Result)
	}
}

func TestResponseStructure(t *testing.T) {
	_, engine := setupTestServer()

	request := Request{
		JSONRPC: "2.0",
		Method:  "test.echo",
		Params:  json.RawMessage(`{"key": "value"}`),
		ID:      42,
	}

	body, _ := json.Marshal(request)
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// Verify response structure
	if response.JSONRPC != "2.0" {
		t.Errorf("Expected jsonrpc '2.0', got '%s'", response.JSONRPC)
	}

	if response.Result == nil {
		t.Error("Expected result in response")
	}

	if response.Error != nil {
		t.Errorf("Expected no error, got: %v", response.Error)
	}

	// JSON unmarshals numbers to float64 when target is interface{}
	if id, ok := response.ID.(float64); !ok || id != 42 {
		t.Errorf("Expected ID 42, got %v (type %T)", response.ID, response.ID)
	}
}

func TestErrorStructure(t *testing.T) {
	_, engine := setupTestServer()

	request := Request{
		JSONRPC: "2.0",
		Method:  "test.nonexistent",
		Params:  json.RawMessage(`{}`),
		ID:      1,
	}

	body, _ := json.Marshal(request)
	req := httptest.NewRequest("POST", "/jsonrpc", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	var response Response
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Error == nil {
		t.Fatal("Expected error in response")
	}

	// Verify error structure
	if response.Error.Code == 0 {
		t.Error("Expected non-zero error code")
	}

	if response.Error.Message == "" {
		t.Error("Expected error message")
	}

	if response.JSONRPC != "2.0" {
		t.Errorf("Expected jsonrpc '2.0', got '%s'", response.JSONRPC)
	}

	// JSON unmarshals numbers to float64 when target is interface{}
	if id, ok := response.ID.(float64); !ok || id != 1 {
		t.Errorf("Expected ID 1, got %v (type %T)", response.ID, response.ID)
	}
}
