package domain

import (
	"context"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/env"
)

func TestNewFunctionContext(t *testing.T) {
	// Test with empty context
	ctx := context.Background()
	fc := NewFunctionContext(ctx)

	if fc.UserID != 0 {
		t.Errorf("expected UserID 0, got %d", fc.UserID)
	}
	if fc.OrganisationID != 0 {
		t.Errorf("expected CompanyID 0, got %d", fc.OrganisationID)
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
	ctx := context.WithValue(context.Background(), ContextKeyOrganisationID, int64(5))
	fc := NewFunctionContext(ctx)

	if fc.OrganisationID != 5 {
		t.Errorf("expected CompanyID 5, got %d", fc.OrganisationID)
	}
}

func TestNewFunctionContextWithStringCompanyID(t *testing.T) {
	// Test with string "company_id" key
	ctx := context.WithValue(context.Background(), "company_id", int64(10))
	fc := NewFunctionContext(ctx)

	if fc.OrganisationID != 10 {
		t.Errorf("expected CompanyID 10, got %d", fc.OrganisationID)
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
	fc := &FunctionContext{UserID: 100, OrganisationID: 5}
	ctx := context.Background()
	_ = fc

	// Test user.id
	ctxWithUID := context.WithValue(ctx, ContextKeyUserID, int64(100))
	ctxWithCID := context.WithValue(ctxWithUID, ContextKeyOrganisationID, int64(5))
	result := EvaluateDomainValue(ctxWithCID, "user.id")
	if result != int64(100) {
		t.Errorf("expected 100, got %v", result)
	}
}

func TestEvaluateContextExpression_UserCompanyID(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyOrganisationID, int64(7))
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
	ctx := context.WithValue(context.Background(), ContextKeyOrganisationID, int64(3))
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

func TestEvaluateDomainValue_CaseInsensitiveFunctions(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(999))

	// TODAY()
	result := EvaluateDomainValue(ctx, "TODAY()")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}
	expected := time.Now().Format("2006-01-02")
	if str != expected {
		t.Errorf("expected %s, got %s", expected, str)
	}

	// UID()
	result = EvaluateDomainValue(ctx, "UID()")
	if result != int64(999) {
		t.Errorf("expected 999, got %v", result)
	}

	// NOW()
	result = EvaluateDomainValue(ctx, "NOW()")
	str, ok = result.(string)
	if !ok || len(str) < 10 {
		t.Errorf("expected datetime string, got %v", result)
	}

	// CONTEXT_TODAY()
	result = EvaluateDomainValue(ctx, "CONTEXT_TODAY()")
	if result != expected {
		t.Errorf("expected %s, got %v", expected, result)
	}

	// CURRENT_DATE()
	result = EvaluateDomainValue(ctx, "CURRENT_DATE()")
	if result != expected {
		t.Errorf("expected %s, got %v", expected, result)
	}
}

func TestEvaluateDomainValue_UnknownFunction(t *testing.T) {
	ctx := context.Background()

	// An unknown function call should be returned as the literal string
	result := EvaluateDomainValue(ctx, "unknown_func()")
	if result != "unknown_func()" {
		t.Errorf("expected 'unknown_func()', got %v", result)
	}

	result = EvaluateDomainValue(ctx, "custom_fn()")
	if result != "custom_fn()" {
		t.Errorf("expected 'custom_fn()', got %v", result)
	}
}

func TestEvaluateDomainValue_ComplexTypes(t *testing.T) {
	ctx := context.Background()

	// Float
	if res := EvaluateDomainValue(ctx, 3.14159); res != 3.14159 {
		t.Errorf("expected 3.14159, got %v", res)
	}

	// Boolean
	if res := EvaluateDomainValue(ctx, true); res != true {
		t.Errorf("expected true, got %v", res)
	}
	if res := EvaluateDomainValue(ctx, false); res != false {
		t.Errorf("expected false, got %v", res)
	}

	// Nil
	if res := EvaluateDomainValue(ctx, nil); res != nil {
		t.Errorf("expected nil, got %v", res)
	}

	// Slice
	sliceVal := []interface{}{1, 2, 3}
	resSlice := EvaluateDomainValue(ctx, sliceVal)
	if res, ok := resSlice.([]interface{}); !ok || len(res) != 3 {
		t.Errorf("expected slice of len 3, got %v", resSlice)
	}
}

func TestEvaluateContextExpression_Patterns(t *testing.T) {
	ctx := context.Background()

	// Invalid context expressions (not matching regex) should return original value
	if res := EvaluateDomainValue(ctx, "user."); res != "user." {
		t.Errorf("expected 'user.', got %v", res)
	}
	if res := EvaluateDomainValue(ctx, "context."); res != "context." {
		t.Errorf("expected 'context.', got %v", res)
	}
	if res := EvaluateDomainValue(ctx, "other.field"); res != "other.field" {
		t.Errorf("expected 'other.field', got %v", res)
	}
	if res := EvaluateDomainValue(ctx, "user.nested.field"); res != "user.nested.field" {
		t.Errorf("expected 'user.nested.field', got %v", res)
	}
}

func TestEvaluateDateExpression_MoreArithmetic(t *testing.T) {
	ctx := context.Background()

	// today() + 0
	res := EvaluateDomainValue(ctx, "today() + 0")
	expected := time.Now().Format("2006-01-02")
	if res != expected {
		t.Errorf("expected %s, got %v", expected, res)
	}

	// today() - 0
	res = EvaluateDomainValue(ctx, "today() - 0")
	if res != expected {
		t.Errorf("expected %s, got %v", expected, res)
	}

	// today() + 365
	res = EvaluateDomainValue(ctx, "today() + 365")
	expectedFuture := time.Now().AddDate(0, 0, 365).Format("2006-01-02")
	if res != expectedFuture {
		t.Errorf("expected %s, got %v", expectedFuture, res)
	}

	// today() - 365
	res = EvaluateDomainValue(ctx, "today() - 365")
	expectedPast := time.Now().AddDate(0, 0, -365).Format("2006-01-02")
	if res != expectedPast {
		t.Errorf("expected %s, got %v", expectedPast, res)
	}

	// now() + 0
	resNow := EvaluateDomainValue(ctx, "now() + 0")
	if str, ok := resNow.(string); !ok || len(str) < 10 {
		t.Errorf("expected formatted datetime, got %v", resNow)
	}

	// now() - 10
	resNowMinus := EvaluateDomainValue(ctx, "now() - 10")
	if str, ok := resNowMinus.(string); !ok || len(str) < 10 {
		t.Errorf("expected formatted datetime, got %v", resNowMinus)
	}
}

func TestEvaluateDomain_ComplexMixedExpressions(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(777))
	ctx = context.WithValue(ctx, ContextKeyOrganisationID, int64(888))

	domain := Domain{
		[]interface{}{"create_uid", "=", "user.id"},
		[]interface{}{"company_id", "=", "context.company_id"},
		[]interface{}{"create_date", ">=", "today() - 7"},
		[]interface{}{"write_date", "<=", "now()"},
		[]interface{}{"partner_id", "=", "user.partner_id"},
		[]interface{}{"lang", "=", "context.lang"},
		[]interface{}{"tz", "=", "context.tz"},
	}

	result := EvaluateDomain(ctx, domain)
	if len(result) != 7 {
		t.Fatalf("expected 7 conditions, got %d", len(result))
	}

	c0 := result[0].([]interface{})
	if c0[2] != int64(777) {
		t.Errorf("expected user.id 777, got %v", c0[2])
	}

	c1 := result[1].([]interface{})
	if c1[2] != int64(888) {
		t.Errorf("expected company_id 888, got %v", c1[2])
	}

	c2 := result[2].([]interface{})
	expectedDate := time.Now().AddDate(0, 0, -7).Format("2006-01-02")
	if c2[2] != expectedDate {
		t.Errorf("expected today() - 7 %s, got %v", expectedDate, c2[2])
	}

	c3 := result[3].([]interface{})
	if str, ok := c3[2].(string); !ok || len(str) < 10 {
		t.Errorf("expected datetime string, got %v", c3[2])
	}

	c4 := result[4].([]interface{})
	if c4[2] != int64(777) {
		t.Errorf("expected partner_id 777, got %v", c4[2])
	}

	c5 := result[5].([]interface{})
	if c5[2] != "en_US" {
		t.Errorf("expected context.lang en_US, got %v", c5[2])
	}

	c6 := result[6].([]interface{})
	if str, ok := c6[2].(string); !ok || str == "" {
		t.Errorf("expected non-empty context.tz, got %v", c6[2])
	}
}

func TestParseWithContext_AdvancedScenarios(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(55))
	ctx = context.WithValue(ctx, ContextKeyOrganisationID, int64(12))

	// Test 1: Nil context handling / empty domain
	sql, args, err := ParseWithContext(context.Background(), Domain{}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sql != "" || len(args) != 0 {
		t.Errorf("expected empty SQL and args for empty domain, got sql=%q, args=%v", sql, args)
	}

	// Test 2: Unknown context variable produces IS NULL in SQL
	domainUnknown := Domain{
		[]interface{}{"custom_field", "=", "user.non_existent"},
	}
	sql, args, err = ParseWithContext(ctx, domainUnknown, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sql != `"custom_field" IS NULL` {
		t.Errorf("expected '\"custom_field\" IS NULL', got %q", sql)
	}
	if len(args) != 0 {
		t.Errorf("expected 0 args for IS NULL, got %d", len(args))
	}

	// Test 3: Unknown context variable with != produces IS NOT NULL in SQL
	domainUnknownNot := Domain{
		[]interface{}{"custom_field", "!=", "user.non_existent"},
	}
	sql, args, err = ParseWithContext(ctx, domainUnknownNot, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sql != `"custom_field" IS NOT NULL` {
		t.Errorf("expected '\"custom_field\" IS NOT NULL', got %q", sql)
	}

	// Test 4: Complex nested domain with logical OR and AND and functions
	complexDomain := Domain{
		[]interface{}{"|",
			[]interface{}{"&",
				[]interface{}{"user_id", "=", "user.id"},
				[]interface{}{"date", ">=", "today() - 14"},
			},
			[]interface{}{"company_id", "=", "context.company_id"},
		},
	}
	sql, args, err = ParseWithContext(ctx, complexDomain, "res_lead")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sql == "" {
		t.Error("expected non-empty SQL")
	}
	if len(args) != 3 {
		t.Fatalf("expected 3 args, got %d (%v)", len(args), args)
	}
	if args[0] != int64(55) {
		t.Errorf("expected arg[0] to be 55, got %v", args[0])
	}
	expected14 := time.Now().AddDate(0, 0, -14).Format("2006-01-02")
	if args[1] != expected14 {
		t.Errorf("expected arg[1] to be %s, got %v", expected14, args[1])
	}
	if args[2] != int64(12) {
		t.Errorf("expected arg[2] to be 12, got %v", args[2])
	}
}

func TestParseSimpleWithContext_AdvancedScenarios(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(33))
	ctx = context.WithValue(ctx, ContextKeyOrganisationID, int64(44))

	// Test empty domain
	sql, args, err := ParseSimpleWithContext(ctx, Domain{}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sql != "" || len(args) != 0 {
		t.Errorf("expected empty SQL and args, got sql=%q, args=%v", sql, args)
	}

	// Test multiple conditions with table alias
	domain := Domain{
		[]interface{}{"user_id", "=", "user.id"},
		[]interface{}{"company_id", "=", "context.company_id"},
		[]interface{}{"date", ">=", "today() + 7"},
	}
	sql, args, err = ParseSimpleWithContext(ctx, domain, "p")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sql == "" {
		t.Error("expected non-empty SQL")
	}
	if len(args) != 3 {
		t.Fatalf("expected 3 args, got %d", len(args))
	}
	if args[0] != int64(33) || args[1] != int64(44) {
		t.Errorf("unexpected args: %v", args)
	}

	// Test invalid condition structure in simple domain
	invalidDomain := Domain{
		[]interface{}{"user_id", "="},
	}
	_, _, err = ParseSimpleWithContext(ctx, invalidDomain, "")
	if err == nil {
		t.Error("expected error for invalid simple domain condition")
	}
}

func TestEvaluateDomainValue_CompanyFunctions(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyOrganisationID, int64(99))

	// Test company_id()
	res := EvaluateDomainValue(ctx, "company_id()")
	if res != int64(99) {
		t.Errorf("expected 99, got %v", res)
	}

	// Test company()
	res = EvaluateDomainValue(ctx, "company()")
	if res != int64(99) {
		t.Errorf("expected 99, got %v", res)
	}

	// Test active_ids()
	res = EvaluateDomainValue(ctx, "active_ids()")
	if slice, ok := res.([]interface{}); !ok || len(slice) != 0 {
		t.Errorf("expected empty slice, got %v", res)
	}

	// Test active_model()
	res = EvaluateDomainValue(ctx, "active_model()")
	if res != "" {
		t.Errorf("expected empty string, got %v", res)
	}
}

func TestEvaluateDomain_SliceValueEvaluation(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(42))
	ctx = context.WithValue(ctx, ContextKeyOrganisationID, int64(84))

	domain := Domain{
		[]interface{}{"user_id", "in", []interface{}{"user.id", "uid()"}},
		[]interface{}{"company_id", "in", []string{"company_id()", "user.company_id"}},
	}

	res := EvaluateDomain(ctx, domain)
	if len(res) != 2 {
		t.Fatalf("expected 2 conditions, got %d", len(res))
	}

	c0 := res[0].([]interface{})
	slice0 := c0[2].([]interface{})
	if len(slice0) != 2 || slice0[0] != int64(42) || slice0[1] != int64(42) {
		t.Errorf("expected [42, 42], got %v", slice0)
	}

	c1 := res[1].([]interface{})
	slice1 := c1[2].([]interface{})
	if len(slice1) != 2 || slice1[0] != int64(84) || slice1[1] != int64(84) {
		t.Errorf("expected [84, 84], got %v", slice1)
	}
}

func TestParseWithContext_TypedSlicesIn(t *testing.T) {
	ctx := context.Background()

	// int64 slice
	domain64 := Domain{
		[]interface{}{"id", "in", []int64{1, 2, 3}},
	}
	sql, args, err := ParseWithContext(ctx, domain64, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sql != `"id" IN ($1, $2, $3)` || len(args) != 3 {
		t.Errorf("expected IN with 3 args, got sql=%q, args=%v", sql, args)
	}

	// string slice
	domainStr := Domain{
		[]interface{}{"state", "not in", []string{"draft", "cancel"}},
	}
	sql, args, err = ParseWithContext(ctx, domainStr, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sql != `"state" NOT IN ($1, $2)` || len(args) != 2 {
		t.Errorf("expected NOT IN with 2 args, got sql=%q, args=%v", sql, args)
	}
}

func TestNewFunctionContextReadsEnvironmentLocale(t *testing.T) {
	e := env.New(context.Background(), nil, 0)
	e = e.WithLang("fr_FR").WithTz("Europe/Paris")
	ctx := env.WithEnv(context.Background(), e)

	fc := NewFunctionContext(ctx)
	if fc.Lang != "fr_FR" {
		t.Errorf("expected Lang fr_FR, got %q", fc.Lang)
	}
	if name := fc.Timezone.String(); name != "Europe/Paris" {
		t.Errorf("expected Timezone Europe/Paris, got %q", name)
	}
}

func TestNewFunctionContextReadsEnvironmentIdentity(t *testing.T) {
	e := env.New(context.Background(), nil, 0)
	e = e.WithUser(42).WithOrganisation(5)
	ctx := env.WithEnv(context.Background(), e)

	fc := NewFunctionContext(ctx)
	if fc.UserID != 42 {
		t.Errorf("expected UserID 42 from env, got %d", fc.UserID)
	}
	if fc.OrganisationID != 5 {
		t.Errorf("expected CompanyID 5 from env, got %d", fc.OrganisationID)
	}
}

func TestEvaluateDomainValue_UidFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithUser(42)
	ctx := env.WithEnv(context.Background(), e)

	if got := EvaluateDomainValue(ctx, "uid()"); got != int64(42) {
		t.Errorf("expected uid() 42 from env, got %v (%T)", got, got)
	}
	if got := EvaluateDomainValue(ctx, "user"); got != int64(42) {
		t.Errorf("expected user 42 from env, got %v (%T)", got, got)
	}
}

func TestEvaluateDomainValue_CompanyFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithOrganisation(5)
	ctx := env.WithEnv(context.Background(), e)

	if got := EvaluateDomainValue(ctx, "company_id()"); got != int64(5) {
		t.Errorf("expected company_id() 5 from env, got %v (%T)", got, got)
	}
	if got := EvaluateDomainValue(ctx, "company"); got != int64(5) {
		t.Errorf("expected company 5 from env, got %v (%T)", got, got)
	}
}

func TestEvaluateDomainValue_ContextUidFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithUser(42)
	ctx := env.WithEnv(context.Background(), e)

	if got := EvaluateDomainValue(ctx, "context.uid"); got != int64(42) {
		t.Errorf("expected context.uid 42 from env, got %v (%T)", got, got)
	}
}

func TestEvaluateDomainValue_ContextCompanyIDFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithOrganisation(5)
	ctx := env.WithEnv(context.Background(), e)

	if got := EvaluateDomainValue(ctx, "context.company_id"); got != int64(5) {
		t.Errorf("expected context.company_id 5 from env, got %v (%T)", got, got)
	}
}

func TestEvaluateDomainValue_UserCompanyIDFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithOrganisation(5)
	ctx := env.WithEnv(context.Background(), e)

	if got := EvaluateDomainValue(ctx, "user.company_id"); got != int64(5) {
		t.Errorf("expected user.company_id 5 from env, got %v (%T)", got, got)
	}
}

func TestEvaluateDomainValue_ContextLangFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithLang("fr_FR")
	ctx := env.WithEnv(context.Background(), e)

	result := EvaluateDomainValue(ctx, "context.lang")
	if result != "fr_FR" {
		t.Errorf("expected context.lang fr_FR, got %v", result)
	}
}

func TestEvaluateDomainValue_ContextTzFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithTz("America/New_York")
	ctx := env.WithEnv(context.Background(), e)

	result := EvaluateDomainValue(ctx, "context.tz")
	if result != "America/New_York" {
		t.Errorf("expected context.tz America/New_York, got %v", result)
	}
}

func TestEvaluateDomainValue_ArbitraryContextFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithContext("active_id", int64(42))
	ctx := env.WithEnv(context.Background(), e)

	result := EvaluateDomainValue(ctx, "context.active_id")
	if result != int64(42) {
		t.Errorf("expected context.active_id 42, got %v (%T)", result, result)
	}
}

func TestEvaluateDomainValue_ArbitraryContextMissingFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0)
	ctx := env.WithEnv(context.Background(), e)

	result := EvaluateDomainValue(ctx, "context.not_set")
	if result != nil {
		t.Errorf("expected nil for missing context key, got %v", result)
	}
}

func TestEvaluateDomain_ArbitraryContextValue(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithContext("active_id", int64(7))
	ctx := env.WithEnv(context.Background(), e)

	domain := Domain{
		[]interface{}{"id", "=", "active_id()"},
	}
	evaluated := EvaluateDomain(ctx, domain)
	cond, ok := evaluated[0].([]interface{})
	if !ok {
		t.Fatalf("expected condition tuple, got %T", evaluated[0])
	}
	if cond[2] != int64(7) {
		t.Errorf("expected domain value 7, got %v (%T)", cond[2], cond[2])
	}
}

func TestBuiltinActiveIDFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithContext("active_id", int64(42))
	ctx := env.WithEnv(context.Background(), e)

	result := EvaluateDomainValue(ctx, "active_id()")
	if result != int64(42) {
		t.Errorf("expected active_id() 42, got %v (%T)", result, result)
	}
}

func TestBuiltinActiveIDFloatFromEnv(t *testing.T) {
	// JSON decoders often produce float64 for numeric context values.
	e := env.New(context.Background(), nil, 0).WithContext("active_id", float64(42))
	ctx := env.WithEnv(context.Background(), e)

	result := EvaluateDomainValue(ctx, "active_id()")
	if result != int64(42) {
		t.Errorf("expected active_id() 42, got %v (%T)", result, result)
	}
}

func TestBuiltinActiveIDsFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithContext("active_ids", []int64{1, 2, 3})
	ctx := env.WithEnv(context.Background(), e)

	result := EvaluateDomainValue(ctx, "active_ids()")
	slice, ok := result.([]interface{})
	if !ok {
		t.Fatalf("expected []interface{}, got %T", result)
	}
	if len(slice) != 3 || slice[0] != int64(1) || slice[2] != int64(3) {
		t.Errorf("expected [1 2 3], got %v", slice)
	}
}

func TestBuiltinActiveModelFromEnv(t *testing.T) {
	e := env.New(context.Background(), nil, 0).WithContext("active_model", "res.partner")
	ctx := env.WithEnv(context.Background(), e)

	result := EvaluateDomainValue(ctx, "active_model()")
	if result != "res.partner" {
		t.Errorf("expected active_model() res.partner, got %v", result)
	}
}

func TestBuiltinTodayUsesTimezone(t *testing.T) {
	// Kiritimati is UTC+14: midnight UTC on Jan 1 is already Jan 2 local time.
	loc, err := time.LoadLocation("Pacific/Kiritimati")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	fc := &FunctionContext{
		Now:      time.Date(2024, 1, 1, 23, 0, 0, 0, time.UTC),
		Timezone: loc,
		Lang:     "en_US",
	}
	if got := builtinFunctions["today"](fc); got != "2024-01-02" {
		t.Errorf("expected today() 2024-01-02 in Kiritimati, got %v", got)
	}
	if got := builtinFunctions["context_today"](fc); got != "2024-01-02" {
		t.Errorf("expected context_today() 2024-01-02 in Kiritimati, got %v", got)
	}
}

func TestBuiltinTodayTimezoneRolloverBack(t *testing.T) {
	// America/New_York is UTC-5: 02:00 UTC on Jan 1 is Dec 31 local time.
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	fc := &FunctionContext{
		Now:      time.Date(2024, 1, 1, 2, 0, 0, 0, time.UTC),
		Timezone: loc,
		Lang:     "en_US",
	}
	if got := builtinFunctions["today"](fc); got != "2023-12-31" {
		t.Errorf("expected today() 2023-12-31 in New York, got %v", got)
	}
}
