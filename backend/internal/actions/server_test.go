package actions

import (
	"context"
	"fmt"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

func TestNewServerActionExecutor(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	if executor == nil {
		t.Fatal("NewServerActionExecutor should return non-nil")
	}
	if executor.handlers == nil {
		t.Error("handlers map should be initialized")
	}
}

func TestRegisterHandler(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)

	handler := func(ctx context.Context, params map[string]interface{}) (interface{}, error) {
		return "result", nil
	}

	executor.RegisterHandler("test_code", handler)

	executor.mu.RLock()
	_, exists := executor.handlers["test_code"]
	executor.mu.RUnlock()

	if !exists {
		t.Error("Handler should be registered with code 'test_code'")
	}
}

func TestExecuteCodeAction_WithHandler(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	var receivedParams map[string]interface{}
	executor.RegisterHandler("my_action", func(ctx context.Context, params map[string]interface{}) (interface{}, error) {
		receivedParams = params
		return "done", nil
	})

	action := map[string]interface{}{
		"code":  "my_action",
		"state": "code",
		"name":  "Test Action",
	}
	activeCtx := &ActionContext{
		ActiveID:       42,
		ActiveIDs:      []int64{42, 43},
		ActiveModel:    "sale.order",
		UserID:         1,
		OrganisationID: 1,
	}

	result, err := executor.executeCodeAction(ctx, action, activeCtx)
	if err != nil {
		t.Fatalf("executeCodeAction() error = %v", err)
	}
	if result != "done" {
		t.Errorf("Expected result 'done', got %v", result)
	}
	if receivedParams == nil {
		t.Fatal("Handler should have received params")
	}
	if receivedParams["active_id"] != int64(42) {
		t.Errorf("active_id = %v, want 42", receivedParams["active_id"])
	}
	if receivedParams["active_model"] != "sale.order" {
		t.Errorf("active_model = %v, want 'sale.order'", receivedParams["active_model"])
	}
}

func TestExecuteCodeAction_NoHandler(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	action := map[string]interface{}{
		"code": "nonexistent_code",
	}

	_, err := executor.executeCodeAction(ctx, action, nil)
	if err == nil {
		t.Error("Expected error for unregistered handler")
	}
	if err.Error() != "no handler registered for code: nonexistent_code" {
		t.Errorf("Unexpected error message: %v", err)
	}
}

func TestExecuteCodeAction_NoCode(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	action := map[string]interface{}{
		"state": "code",
	}

	_, err := executor.executeCodeAction(ctx, action, nil)
	if err == nil {
		t.Error("Expected error when no code defined")
	}
	if err.Error() != "no code defined for action" {
		t.Errorf("Unexpected error message: %v", err)
	}
}

func TestExecuteObjectWrite_NoActiveRecordIsNoOp(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	action := map[string]interface{}{}

	// The reference's object_write runner returns without writing when the
	// action has no active record; run() then answers False.
	for name, activeCtx := range map[string]*ActionContext{
		"nil context":   nil,
		"empty records": {ActiveIDs: []int64{}},
	} {
		result, err := executor.executeObjectWrite(ctx, action, activeCtx)
		if err != nil {
			t.Errorf("%s: expected no-op, got error %v", name, err)
			continue
		}
		if result != false {
			t.Errorf("%s: result = %#v, want false", name, result)
		}
	}
}

// TestActiveRecordIDs pins the fallback the reference runners use: active_ids
// when present, otherwise the singular active_id, otherwise none.
func TestActiveRecordIDs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		context *ActionContext
		want    []int64
	}{
		{"nil context", nil, nil},
		{"empty", &ActionContext{}, nil},
		{"active_ids", &ActionContext{ActiveID: 9, ActiveIDs: []int64{1, 2}}, []int64{1, 2}},
		{"singular active_id", &ActionContext{ActiveID: 7}, []int64{7}},
		{"zero active_id", &ActionContext{ActiveID: 0, ActiveIDs: []int64{}}, nil},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := activeRecordIDs(tc.context)
			if len(got) != len(tc.want) {
				t.Fatalf("activeRecordIDs(%+v) = %v, want %v", tc.context, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("activeRecordIDs(%+v) = %v, want %v", tc.context, got, tc.want)
				}
			}
		})
	}
}

// TestExecuteObjectCreate_NoActiveRecordIsNoOp pins the reference's
// object_create runner: with no active record it does not create, even when the
// action is otherwise fully configured, and run() answers False.
func TestExecuteObjectCreate_NoActiveRecordIsNoOp(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	action := map[string]interface{}{
		"state":         "object_create",
		"crud_model_id": int64(42),
		"value":         `{"name": "should not be created"}`,
	}
	for name, activeCtx := range map[string]*ActionContext{
		"nil context":   nil,
		"empty records": {ActiveIDs: []int64{}},
	} {
		result, err := executor.executeObjectCreate(ctx, action, activeCtx)
		if err != nil {
			t.Errorf("%s: expected no-op, got error %v", name, err)
			continue
		}
		if result != false {
			t.Errorf("%s: result = %#v, want false", name, result)
		}
	}
}

func TestExecuteMultiAction_NoChildren(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	action := map[string]interface{}{}

	_, err := executor.executeMultiAction(ctx, action, nil)
	if err == nil {
		t.Error("Expected error with no child actions")
	}
	if err.Error() != "no child actions defined" {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestExecuteAction_UnsupportedType(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	action := map[string]interface{}{
		"state": "unsupported_type",
		"name":  "Bad Action",
	}

	_, err := executor.executeAction(ctx, action, nil)
	if err == nil {
		t.Error("Expected error for unsupported action type")
	}
	if err.Error() != "unsupported action type: unsupported_type" {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestExecuteCodeAction_NilActiveCtx(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	var receivedParams map[string]interface{}
	executor.RegisterHandler("test_nil_ctx", func(ctx context.Context, params map[string]interface{}) (interface{}, error) {
		receivedParams = params
		return "ok", nil
	})

	action := map[string]interface{}{
		"code": "test_nil_ctx",
	}

	result, err := executor.executeCodeAction(ctx, action, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != "ok" {
		t.Errorf("Expected 'ok', got %v", result)
	}
	// With nil activeCtx, params should only contain "action"
	if _, ok := receivedParams["active_id"]; ok {
		t.Error("Should not have active_id with nil activeCtx")
	}
}

func TestGetServerActionExecutorOrNil(t *testing.T) {
	old := globalExecutor
	defer func() { globalExecutor = old }()

	globalExecutor = nil
	if e := GetServerActionExecutorOrNil(); e != nil {
		t.Error("Expected nil when not initialized")
	}

	globalExecutor = &ServerActionExecutor{}
	if e := GetServerActionExecutorOrNil(); e == nil {
		t.Error("Expected non-nil when initialized")
	}
}

func TestExecuteAction_CodeDispatch(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	handlerCalled := false
	executor.RegisterHandler("dispatch_test", func(ctx context.Context, params map[string]interface{}) (interface{}, error) {
		handlerCalled = true
		return "dispatched", nil
	})

	// executeAction with state=code should dispatch to executeCodeAction
	action := map[string]interface{}{
		"state": "code",
		"code":  "dispatch_test",
		"name":  "Dispatch Test",
	}

	result, err := executor.executeAction(ctx, action, nil)
	if err != nil {
		t.Fatalf("executeAction() error = %v", err)
	}
	if !handlerCalled {
		t.Error("Expected handler to be called through dispatch")
	}
	if result != "dispatched" {
		t.Errorf("Expected 'dispatched', got %v", result)
	}
}

func TestExecuteAction_DefaultsToCode(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	executor.RegisterHandler("default_test", func(ctx context.Context, params map[string]interface{}) (interface{}, error) {
		return "default_code", nil
	})

	// When state is not set, should default to "code"
	action := map[string]interface{}{
		"code": "default_test",
		"name": "Default Test",
	}

	result, err := executor.executeAction(ctx, action, nil)
	if err != nil {
		t.Fatalf("executeAction() error = %v", err)
	}
	if result != "default_code" {
		t.Errorf("Expected 'default_code', got %v", result)
	}
}

func TestExecuteObjectCreate_NoCrudModelID(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	action := map[string]interface{}{
		"state": "object_create",
		"name":  "Create without crud_model_id",
	}

	// An active record is required for the runner to do any work at all; with
	// one present the missing crud_model_id is still a configuration error.
	activeCtx := &ActionContext{ActiveID: 1, ActiveIDs: []int64{1}}
	_, err := executor.executeObjectCreate(ctx, action, activeCtx)
	if err == nil {
		t.Error("Expected error when crud_model_id is missing")
	}
	if err.Error() != "no crud_model_id defined" {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestExecuteObjectWrite_NoValues(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
	}
	reg.Register(registry.NewModel("test.write.model", "test_write_model", "Test Write", "", fields))

	executor := NewServerActionExecutor(nil, reg)
	ctx := context.Background()

	action := map[string]interface{}{
		"state": "object_write",
		"name":  "Write without values",
	}
	activeCtx := &ActionContext{
		ActiveIDs:   []int64{1, 2},
		ActiveModel: "test.write.model",
	}

	// Without values JSON, should error
	_, err := executor.executeObjectWrite(ctx, action, activeCtx)
	if err == nil {
		t.Error("Expected error when no values defined")
	}
	if err.Error() != "no values to write" {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestExecuteMultiAction_InvalidChildIDsString(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	action := map[string]interface{}{
		"child_ids": "not valid json",
	}

	_, err := executor.executeMultiAction(ctx, action, nil)
	if err == nil {
		t.Error("Expected error when child_ids string is invalid JSON")
	}
}

func TestInitServerActionExecutor(t *testing.T) {
	old := globalExecutor
	defer func() { globalExecutor = old }()

	e := InitServerActionExecutor(nil, nil)
	if e == nil {
		t.Fatal("InitServerActionExecutor should return non-nil")
	}
	if globalExecutor != e {
		t.Error("Expected globalExecutor to be set")
	}
}

func TestGetServerActionExecutor_Panic(t *testing.T) {
	old := globalExecutor
	defer func() { globalExecutor = old }()

	globalExecutor = nil
	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected panic when globalExecutor is nil")
		}
	}()
	GetServerActionExecutor()
}

func TestExecuteAction_ObjectWriteDispatch(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	// object_write with no active record is a no-op through dispatch, matching
	// the reference's run() returning False.
	action := map[string]interface{}{
		"state": "object_write",
		"name":  "Write Dispatch",
	}

	result, err := executor.executeAction(ctx, action, nil)
	if err != nil {
		t.Errorf("Expected no-op for object_write with nil activeCtx, got error %v", err)
	}
	if result != false {
		t.Errorf("result = %#v, want false", result)
	}
}

func TestExecuteAction_ObjectCreateDispatch(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	// object_create without crud_model_id should error through dispatch, but
	// only once an active record lets the runner reach that check.
	action := map[string]interface{}{
		"state": "object_create",
		"name":  "Create Dispatch",
	}

	activeCtx := &ActionContext{ActiveID: 1, ActiveIDs: []int64{1}}
	_, err := executor.executeAction(ctx, action, activeCtx)
	if err == nil {
		t.Error("Expected error for object_create without crud_model_id")
	}
	if err.Error() != "no crud_model_id defined" {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestExecuteAction_MultiDispatch(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	// multi with no children should error through dispatch
	action := map[string]interface{}{
		"state": "multi",
		"name":  "Multi Dispatch",
	}

	_, err := executor.executeAction(ctx, action, nil)
	if err == nil {
		t.Error("Expected error for multi with no child actions")
	}
}

func TestExecuteCodeAction_HandlerReturnsError(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	executor.RegisterHandler("error_handler", func(ctx context.Context, params map[string]interface{}) (interface{}, error) {
		return nil, fmt.Errorf("handler error")
	})

	action := map[string]interface{}{
		"code": "error_handler",
	}

	_, err := executor.executeCodeAction(ctx, action, nil)
	if err == nil {
		t.Error("Expected error from handler")
	}
	if err.Error() != "handler error" {
		t.Errorf("Expected 'handler error', got %v", err)
	}
}

func TestExecuteObjectWrite_InvalidJSON(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
	}
	reg.Register(registry.NewModel("test.json.model", "test_json_model", "Test JSON", "", fields))

	executor := NewServerActionExecutor(nil, reg)
	ctx := context.Background()

	action := map[string]interface{}{
		"value": "{invalid json",
	}
	activeCtx := &ActionContext{
		ActiveIDs:   []int64{1},
		ActiveModel: "test.json.model",
	}

	_, err := executor.executeObjectWrite(ctx, action, activeCtx)
	if err == nil {
		t.Error("Expected error for invalid JSON in value")
	}
}

func TestExecuteObjectWrite_ModelNotInRegistry(t *testing.T) {
	t.Parallel()
	reg := registry.NewRegistry()
	executor := NewServerActionExecutor(nil, reg)
	ctx := context.Background()

	action := map[string]interface{}{
		"value": `{"name":"test"}`,
	}
	activeCtx := &ActionContext{
		ActiveIDs:   []int64{1},
		ActiveModel: "nonexistent.model",
	}

	_, err := executor.executeObjectWrite(ctx, action, activeCtx)
	if err == nil {
		t.Error("Expected error when model not in registry")
	}
}

func TestExecuteMultiAction_ChildIDsFromString_Parsed(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	// child_ids as valid JSON string with empty array (no children to execute)
	action := map[string]interface{}{
		"child_ids": "[]",
	}

	_, err := executor.executeMultiAction(ctx, action, nil)
	if err == nil {
		t.Error("Expected error for empty child IDs")
	}
	if err.Error() != "no child actions defined" {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestExecuteMultiAction_ChildIDsNonNumericSkipped(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	// All child IDs are strings (non-numeric), so they're skipped and the result is empty
	action := map[string]interface{}{
		"child_ids": []interface{}{"skip1", "skip2"},
	}

	result, err := executor.executeMultiAction(ctx, action, nil)
	if err != nil {
		t.Fatalf("executeMultiAction() unexpected error: %v", err)
	}
	resultMap, ok := result.(map[string]interface{})
	if !ok {
		t.Fatal("Expected map result")
	}
	children := resultMap["children"].([]interface{})
	if len(children) != 0 {
		t.Errorf("Expected 0 child results (all skipped), got %d", len(children))
	}
}

func TestExecuteObjectCreate_InvalidJSON(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	// crud_model_id is needed but since it requires DB, we test with int64 type
	// but without DB it will fail at ReadOne - test the type assertion path
	action := map[string]interface{}{
		"crud_model_id": "not_an_int64",
	}

	activeCtx := &ActionContext{ActiveID: 1, ActiveIDs: []int64{1}}
	_, err := executor.executeObjectCreate(ctx, action, activeCtx)
	if err == nil {
		t.Error("Expected error for non-int64 crud_model_id")
	}
	if err.Error() != "no crud_model_id defined" {
		t.Errorf("Unexpected error: %v", err)
	}
}

func TestExecuteCodeAction_AllContextFields(t *testing.T) {
	t.Parallel()
	executor := NewServerActionExecutor(nil, nil)
	ctx := context.Background()

	var receivedParams map[string]interface{}
	executor.RegisterHandler("full_ctx", func(ctx context.Context, params map[string]interface{}) (interface{}, error) {
		receivedParams = params
		return "ok", nil
	})

	action := map[string]interface{}{
		"code": "full_ctx",
	}
	activeCtx := &ActionContext{
		ActiveID:       10,
		ActiveIDs:      []int64{10, 20, 30},
		ActiveModel:    "res.partner",
		UserID:         5,
		OrganisationID: 3,
	}

	_, err := executor.executeCodeAction(ctx, action, activeCtx)
	if err != nil {
		t.Fatal(err)
	}

	if receivedParams["active_id"] != int64(10) {
		t.Errorf("active_id = %v, want 10", receivedParams["active_id"])
	}
	if receivedParams["user_id"] != int64(5) {
		t.Errorf("user_id = %v, want 5", receivedParams["user_id"])
	}
	if receivedParams["company_id"] != int64(3) {
		t.Errorf("company_id = %v, want 3", receivedParams["company_id"])
	}
	ids, ok := receivedParams["active_ids"].([]int64)
	if !ok || len(ids) != 3 {
		t.Errorf("active_ids = %v, want [10 20 30]", receivedParams["active_ids"])
	}
}
