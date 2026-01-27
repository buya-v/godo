package domain

import (
	"context"
	"testing"
	"time"
)

func TestNewFunctionContext(t *testing.T) {
	// Test with empty context
	ctx := context.Background()
	fc := NewFunctionContext(ctx)

	if fc.UserID != 0 {
		t.Errorf("expected UserID 0, got %d", fc.UserID)
	}
	if fc.CompanyID != 0 {
		t.Errorf("expected CompanyID 0, got %d", fc.CompanyID)
	}
	if fc.Now.IsZero() {
		t.Error("expected Now to be set")
	}
	if fc.Timezone == nil {
		t.Error("expected Timezone to be set")
	}
}

func TestNewFunctionContextWithUserID(t *testing.T) {
	// Test with ContextKeyUserID
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(42))
	fc := NewFunctionContext(ctx)

	if fc.UserID != 42 {
		t.Errorf("expected UserID 42, got %d", fc.UserID)
	}
}

func TestNewFunctionContextWithStringUID(t *testing.T) {
	// Test with string "uid" key
	ctx := context.WithValue(context.Background(), "uid", int64(99))
	fc := NewFunctionContext(ctx)

	if fc.UserID != 99 {
		t.Errorf("expected UserID 99, got %d", fc.UserID)
	}
}

func TestNewFunctionContextWithCompanyID(t *testing.T) {
	// Test with ContextKeyCompanyID
	ctx := context.WithValue(context.Background(), ContextKeyCompanyID, int64(5))
	fc := NewFunctionContext(ctx)

	if fc.CompanyID != 5 {
		t.Errorf("expected CompanyID 5, got %d", fc.CompanyID)
	}
}

func TestNewFunctionContextWithStringCompanyID(t *testing.T) {
	// Test with string "company_id" key
	ctx := context.WithValue(context.Background(), "company_id", int64(10))
	fc := NewFunctionContext(ctx)

	if fc.CompanyID != 10 {
		t.Errorf("expected CompanyID 10, got %d", fc.CompanyID)
	}
}

func TestEvaluateDomainValue_Today(t *testing.T) {
	ctx := context.Background()

	// Test today()
	result := EvaluateDomainValue(ctx, "today()")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}

	expected := time.Now().Format("2006-01-02")
	if str != expected {
		t.Errorf("expected %s, got %s", expected, str)
	}
}

func TestEvaluateDomainValue_Now(t *testing.T) {
	ctx := context.Background()

	// Test now()
	result := EvaluateDomainValue(ctx, "now()")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}

	// Should contain date and time
	if len(str) < 10 {
		t.Errorf("expected datetime format, got %s", str)
	}
}

func TestEvaluateDomainValue_UID(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(123))

	result := EvaluateDomainValue(ctx, "uid()")
	if result != int64(123) {
		t.Errorf("expected 123, got %v", result)
	}

	// Test without parentheses (legacy)
	result = EvaluateDomainValue(ctx, "uid")
	if result != int64(123) {
		t.Errorf("expected 123, got %v", result)
	}
}

func TestEvaluateDomainValue_User(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(456))

	result := EvaluateDomainValue(ctx, "user()")
	if result != int64(456) {
		t.Errorf("expected 456, got %v", result)
	}
}

func TestEvaluateDomainValue_ContextToday(t *testing.T) {
	ctx := context.Background()

	result := EvaluateDomainValue(ctx, "context_today()")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}

	expected := time.Now().Format("2006-01-02")
	if str != expected {
		t.Errorf("expected %s, got %s", expected, str)
	}
}

func TestEvaluateDomainValue_CurrentDate(t *testing.T) {
	ctx := context.Background()

	result := EvaluateDomainValue(ctx, "current_date()")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}

	expected := time.Now().Format("2006-01-02")
	if str != expected {
		t.Errorf("expected %s, got %s", expected, str)
	}
}

func TestEvaluateDomainValue_ActiveID(t *testing.T) {
	ctx := context.Background()

	result := EvaluateDomainValue(ctx, "active_id()")
	if result != int64(0) {
		t.Errorf("expected 0, got %v", result)
	}
}

func TestEvaluateDomainValue_NonFunction(t *testing.T) {
	ctx := context.Background()

	// Non-function strings should be returned as-is
	result := EvaluateDomainValue(ctx, "regular_string")
	if result != "regular_string" {
		t.Errorf("expected 'regular_string', got %v", result)
	}

	// Non-string values should be returned as-is
	result = EvaluateDomainValue(ctx, 42)
	if result != 42 {
		t.Errorf("expected 42, got %v", result)
	}
}

func TestEvaluateContextExpression_UserID(t *testing.T) {
	fc := &FunctionContext{UserID: 100, CompanyID: 5}
	ctx := context.Background()
	_ = fc

	// Test user.id
	ctxWithUID := context.WithValue(ctx, ContextKeyUserID, int64(100))
	ctxWithCID := context.WithValue(ctxWithUID, ContextKeyCompanyID, int64(5))
	result := EvaluateDomainValue(ctxWithCID, "user.id")
	if result != int64(100) {
		t.Errorf("expected 100, got %v", result)
	}
}

func TestEvaluateContextExpression_UserCompanyID(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyCompanyID, int64(7))
	result := EvaluateDomainValue(ctx, "user.company_id")
	if result != int64(7) {
		t.Errorf("expected 7, got %v", result)
	}
}

func TestEvaluateContextExpression_UserPartnerID(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(50))
	result := EvaluateDomainValue(ctx, "user.partner_id")
	// partner_id returns UserID as placeholder
	if result != int64(50) {
		t.Errorf("expected 50, got %v", result)
	}
}

func TestEvaluateContextExpression_UserUnknownField(t *testing.T) {
	ctx := context.Background()
	result := EvaluateDomainValue(ctx, "user.unknown_field")
	if result != nil {
		t.Errorf("expected nil, got %v", result)
	}
}

func TestEvaluateContextExpression_ContextUID(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(88))
	result := EvaluateDomainValue(ctx, "context.uid")
	if result != int64(88) {
		t.Errorf("expected 88, got %v", result)
	}
}

func TestEvaluateContextExpression_ContextCompanyID(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyCompanyID, int64(3))
	result := EvaluateDomainValue(ctx, "context.company_id")
	if result != int64(3) {
		t.Errorf("expected 3, got %v", result)
	}
}

func TestEvaluateContextExpression_ContextLang(t *testing.T) {
	ctx := context.Background()
	result := EvaluateDomainValue(ctx, "context.lang")
	if result != "en_US" {
		t.Errorf("expected 'en_US', got %v", result)
	}
}

func TestEvaluateContextExpression_ContextTZ(t *testing.T) {
	ctx := context.Background()
	result := EvaluateDomainValue(ctx, "context.tz")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}
	if str == "" {
		t.Error("expected non-empty timezone")
	}
}

func TestEvaluateContextExpression_ContextUnknown(t *testing.T) {
	ctx := context.Background()
	result := EvaluateDomainValue(ctx, "context.unknown")
	if result != nil {
		t.Errorf("expected nil, got %v", result)
	}
}

func TestEvaluateDateExpression_TodayPlusDays(t *testing.T) {
	ctx := context.Background()
	result := EvaluateDomainValue(ctx, "today() + 7")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}

	expected := time.Now().AddDate(0, 0, 7).Format("2006-01-02")
	if str != expected {
		t.Errorf("expected %s, got %s", expected, str)
	}
}

func TestEvaluateDateExpression_TodayMinusDays(t *testing.T) {
	ctx := context.Background()
	result := EvaluateDomainValue(ctx, "today() - 30")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}

	expected := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	if str != expected {
		t.Errorf("expected %s, got %s", expected, str)
	}
}

func TestEvaluateDateExpression_NowPlusDays(t *testing.T) {
	ctx := context.Background()
	result := EvaluateDomainValue(ctx, "now() + 1")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}

	// Should be datetime format
	if len(str) < 10 {
		t.Errorf("expected datetime format, got %s", str)
	}
}

func TestEvaluateDateExpression_NowMinusDays(t *testing.T) {
	ctx := context.Background()
	result := EvaluateDomainValue(ctx, "now() - 5")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}

	// Should be datetime format
	if len(str) < 10 {
		t.Errorf("expected datetime format, got %s", str)
	}
}

func TestEvaluateDomain_Empty(t *testing.T) {
	ctx := context.Background()
	result := EvaluateDomain(ctx, Domain{})
	if len(result) != 0 {
		t.Errorf("expected empty domain, got %v", result)
	}
}

func TestEvaluateDomain_WithCondition(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(42))

	domain := Domain{
		[]interface{}{"user_id", "=", "uid()"},
	}

	result := EvaluateDomain(ctx, domain)

	if len(result) != 1 {
		t.Fatalf("expected 1 condition, got %d", len(result))
	}

	cond, ok := result[0].([]interface{})
	if !ok {
		t.Fatalf("expected []interface{}, got %T", result[0])
	}

	if cond[2] != int64(42) {
		t.Errorf("expected uid 42, got %v", cond[2])
	}
}

func TestEvaluateDomain_WithNestedDomain(t *testing.T) {
	ctx := context.Background()

	domain := Domain{
		"|",
		[]interface{}{"date", "=", "today()"},
		[]interface{}{"active", "=", true},
	}

	result := EvaluateDomain(ctx, domain)

	if len(result) != 3 {
		t.Fatalf("expected 3 items, got %d", len(result))
	}

	// First should be the OR operator
	if result[0] != "|" {
		t.Errorf("expected '|', got %v", result[0])
	}

	// Second should have today() evaluated
	cond1, ok := result[1].([]interface{})
	if !ok {
		t.Fatalf("expected []interface{}, got %T", result[1])
	}

	dateStr, ok := cond1[2].(string)
	if !ok {
		t.Fatalf("expected string date, got %T", cond1[2])
	}

	expected := time.Now().Format("2006-01-02")
	if dateStr != expected {
		t.Errorf("expected %s, got %s", expected, dateStr)
	}
}

func TestEvaluateDomain_ShortCondition(t *testing.T) {
	ctx := context.Background()

	// Condition with less than 3 elements
	domain := Domain{
		[]interface{}{"field"},
	}

	result := EvaluateDomain(ctx, domain)
	if len(result) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result))
	}
}

func TestEvaluateDomain_EmptySlice(t *testing.T) {
	ctx := context.Background()

	domain := Domain{
		[]interface{}{},
	}

	result := EvaluateDomain(ctx, domain)
	if len(result) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result))
	}
}

func TestParseWithContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(10))

	domain := Domain{
		[]interface{}{"create_uid", "=", "uid()"},
	}

	sql, args, err := ParseWithContext(ctx, domain, "t")
	if err != nil {
		t.Fatalf("ParseWithContext failed: %v", err)
	}

	if sql == "" {
		t.Error("expected non-empty SQL")
	}

	if len(args) != 1 {
		t.Fatalf("expected 1 arg, got %d", len(args))
	}

	if args[0] != int64(10) {
		t.Errorf("expected arg 10, got %v", args[0])
	}
}

func TestParseSimpleWithContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(20))

	domain := Domain{
		[]interface{}{"user_id", "=", "uid()"},
	}

	sql, args, err := ParseSimpleWithContext(ctx, domain, "")
	if err != nil {
		t.Fatalf("ParseSimpleWithContext failed: %v", err)
	}

	if sql == "" {
		t.Error("expected non-empty SQL")
	}

	if len(args) != 1 {
		t.Fatalf("expected 1 arg, got %d", len(args))
	}

	if args[0] != int64(20) {
		t.Errorf("expected arg 20, got %v", args[0])
	}
}
