package operations

import (
	"context"
	"errors"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

func TestCall_ModelNotFound(t *testing.T) {
	ctx := context.Background()
	reg := registry.NewRegistry()

	// Call with non-existent model
	_, err := Call(ctx, nil, reg, "nonexistent.model", "some_method", nil, nil, nil)

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	var modelNotFoundErr ErrModelNotFound
	if !errors.As(err, &modelNotFoundErr) {
		t.Fatalf("expected ErrModelNotFound, got %T: %v", err, err)
	}

	if modelNotFoundErr.Model != "nonexistent.model" {
		t.Errorf("expected model 'nonexistent.model', got '%s'", modelNotFoundErr.Model)
	}

	// Test error message
	expectedMsg := "model nonexistent.model not found"
	if err.Error() != expectedMsg {
		t.Errorf("expected error message '%s', got '%s'", expectedMsg, err.Error())
	}
}

func TestCall_MethodNotFound(t *testing.T) {
	ctx := context.Background()
	reg := registry.NewRegistry()

	// Register a model but no methods
	fields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	if err := reg.Register(model); err != nil {
		t.Fatalf("failed to register model: %v", err)
	}

	// Call with non-existent method
	_, err := Call(ctx, nil, reg, "test.model", "nonexistent_method", nil, nil, nil)

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	var methodNotFoundErr ErrMethodNotFound
	if !errors.As(err, &methodNotFoundErr) {
		t.Fatalf("expected ErrMethodNotFound, got %T: %v", err, err)
	}

	if methodNotFoundErr.Model != "test.model" {
		t.Errorf("expected model 'test.model', got '%s'", methodNotFoundErr.Model)
	}

	if methodNotFoundErr.Method != "nonexistent_method" {
		t.Errorf("expected method 'nonexistent_method', got '%s'", methodNotFoundErr.Method)
	}

	// Test error message
	expectedMsg := "method nonexistent_method not found on model test.model"
	if err.Error() != expectedMsg {
		t.Errorf("expected error message '%s', got '%s'", expectedMsg, err.Error())
	}
}

func TestCall_Success(t *testing.T) {
	ctx := context.Background()
	reg := registry.NewRegistry()

	// Register a model
	fields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}
	model := registry.NewModel("test.call.model", "test_call_model", "Test Call Model", "base", fields)
	if err := reg.Register(model); err != nil {
		t.Fatalf("failed to register model: %v", err)
	}

	// Register a method
	methodRegistry := registry.GetMethodRegistry()
	methodRegistry.Register("test.call.model", "test_method", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		return map[string]interface{}{
			"ids":     ids,
			"args":    args,
			"kwargs":  kwargs,
			"success": true,
		}, nil
	})

	// Call the method
	ids := []int64{1, 2, 3}
	args := []interface{}{"arg1", 42}
	kwargs := map[string]interface{}{"key": "value"}

	result, err := Call(ctx, nil, reg, "test.call.model", "test_method", ids, args, kwargs)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	resultMap, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map result, got %T", result)
	}

	if resultMap["success"] != true {
		t.Error("expected success to be true")
	}

	resultIDs, ok := resultMap["ids"].([]int64)
	if !ok {
		t.Fatalf("expected ids to be []int64, got %T", resultMap["ids"])
	}
	if len(resultIDs) != 3 {
		t.Errorf("expected 3 ids, got %d", len(resultIDs))
	}
}

func TestCall_MethodReturnsError(t *testing.T) {
	ctx := context.Background()
	reg := registry.NewRegistry()

	// Register a model
	fields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}
	model := registry.NewModel("test.error.model", "test_error_model", "Test Error Model", "base", fields)
	if err := reg.Register(model); err != nil {
		t.Fatalf("failed to register model: %v", err)
	}

	// Register a method that returns an error
	methodRegistry := registry.GetMethodRegistry()
	methodRegistry.Register("test.error.model", "error_method", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		return nil, errors.New("method execution failed")
	})

	// Call the method
	_, err := Call(ctx, nil, reg, "test.error.model", "error_method", nil, nil, nil)

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if err.Error() != "method execution failed" {
		t.Errorf("expected 'method execution failed', got '%s'", err.Error())
	}
}

func TestCall_WithNilParams(t *testing.T) {
	ctx := context.Background()
	reg := registry.NewRegistry()

	// Register a model
	fields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
	}
	model := registry.NewModel("test.nil.model", "test_nil_model", "Test Nil Model", "base", fields)
	if err := reg.Register(model); err != nil {
		t.Fatalf("failed to register model: %v", err)
	}

	// Register a method that handles nil params
	methodRegistry := registry.GetMethodRegistry()
	methodRegistry.Register("test.nil.model", "nil_params_method", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		return map[string]interface{}{
			"ids_nil":    ids == nil,
			"args_nil":   args == nil,
			"kwargs_nil": kwargs == nil,
		}, nil
	})

	// Call with nil parameters
	result, err := Call(ctx, nil, reg, "test.nil.model", "nil_params_method", nil, nil, nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	resultMap := result.(map[string]interface{})
	if resultMap["ids_nil"] != true {
		t.Error("expected ids to be nil")
	}
	if resultMap["args_nil"] != true {
		t.Error("expected args to be nil")
	}
	if resultMap["kwargs_nil"] != true {
		t.Error("expected kwargs to be nil")
	}
}

func TestErrModelNotFound_Error(t *testing.T) {
	err := ErrModelNotFound{Model: "my.model"}
	expected := "model my.model not found"
	if err.Error() != expected {
		t.Errorf("expected '%s', got '%s'", expected, err.Error())
	}
}

func TestErrMethodNotFound_Error(t *testing.T) {
	err := ErrMethodNotFound{Model: "my.model", Method: "my_method"}
	expected := "method my_method not found on model my.model"
	if err.Error() != expected {
		t.Errorf("expected '%s', got '%s'", expected, err.Error())
	}
}
