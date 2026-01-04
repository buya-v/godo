package env

import (
	"context"
	"testing"
)

func TestNew(t *testing.T) {
	ctx := context.Background()
	env := New(ctx, nil, 1)

	if env == nil {
		t.Fatal("expected non-nil environment")
	}
	if env.uid != 1 {
		t.Errorf("expected uid 1, got %d", env.uid)
	}
	if env.su {
		t.Error("expected superuser mode to be false")
	}
	if env.company != 0 {
		t.Errorf("expected company 0, got %d", env.company)
	}
	if env.lang != "en_US" {
		t.Errorf("expected lang 'en_US', got %s", env.lang)
	}
	if env.context == nil {
		t.Error("expected context map to be initialized")
	}
}

func TestEnvironment_UID(t *testing.T) {
	env := New(context.Background(), nil, 42)
	if env.UID() != 42 {
		t.Errorf("expected UID 42, got %d", env.UID())
	}
}

func TestEnvironment_Company(t *testing.T) {
	env := New(context.Background(), nil, 1)
	if env.Company() != 0 {
		t.Errorf("expected Company 0, got %d", env.Company())
	}
}

func TestEnvironment_Lang(t *testing.T) {
	env := New(context.Background(), nil, 1)
	if env.Lang() != "en_US" {
		t.Errorf("expected Lang 'en_US', got %s", env.Lang())
	}
}

func TestEnvironment_IsSuperuser(t *testing.T) {
	env := New(context.Background(), nil, 1)
	if env.IsSuperuser() {
		t.Error("expected IsSuperuser to be false")
	}
}

func TestEnvironment_DB(t *testing.T) {
	db := "mock_db"
	env := New(context.Background(), db, 1)
	if env.DB() != db {
		t.Error("expected DB to return the database")
	}
}

func TestEnvironment_WithUser(t *testing.T) {
	env := New(context.Background(), nil, 1)
	newEnv := env.WithUser(99)

	// Original should be unchanged
	if env.UID() != 1 {
		t.Error("original environment should be unchanged")
	}
	// New should have new user
	if newEnv.UID() != 99 {
		t.Errorf("expected new UID 99, got %d", newEnv.UID())
	}
}

func TestEnvironment_WithCompany(t *testing.T) {
	env := New(context.Background(), nil, 1)
	newEnv := env.WithCompany(5)

	// Original should be unchanged
	if env.Company() != 0 {
		t.Error("original environment should be unchanged")
	}
	// New should have new company
	if newEnv.Company() != 5 {
		t.Errorf("expected new Company 5, got %d", newEnv.Company())
	}
}

func TestEnvironment_WithLang(t *testing.T) {
	env := New(context.Background(), nil, 1)
	newEnv := env.WithLang("fr_FR")

	// Original should be unchanged
	if env.Lang() != "en_US" {
		t.Error("original environment should be unchanged")
	}
	// New should have new lang
	if newEnv.Lang() != "fr_FR" {
		t.Errorf("expected new Lang 'fr_FR', got %s", newEnv.Lang())
	}
}

func TestEnvironment_Sudo(t *testing.T) {
	env := New(context.Background(), nil, 1)
	sudoEnv := env.Sudo()

	// Original should be unchanged
	if env.IsSuperuser() {
		t.Error("original environment should not be superuser")
	}
	// New should be superuser
	if !sudoEnv.IsSuperuser() {
		t.Error("sudo environment should be superuser")
	}
}

func TestEnvironment_WithContext(t *testing.T) {
	env := New(context.Background(), nil, 1)
	newEnv := env.WithContext("key1", "value1")

	// Original should not have the context
	_, ok := env.GetContext("key1")
	if ok {
		t.Error("original environment should not have key1")
	}

	// New should have the context
	val, ok := newEnv.GetContext("key1")
	if !ok {
		t.Error("new environment should have key1")
	}
	if val != "value1" {
		t.Errorf("expected 'value1', got %v", val)
	}
}

func TestEnvironment_WithContexts(t *testing.T) {
	env := New(context.Background(), nil, 1)
	newEnv := env.WithContexts(map[string]interface{}{
		"key1": "value1",
		"key2": 42,
	})

	val1, ok1 := newEnv.GetContext("key1")
	val2, ok2 := newEnv.GetContext("key2")

	if !ok1 || val1 != "value1" {
		t.Error("expected key1 = value1")
	}
	if !ok2 || val2 != 42 {
		t.Error("expected key2 = 42")
	}
}

func TestEnvironment_GetContext_NotFound(t *testing.T) {
	env := New(context.Background(), nil, 1)
	_, ok := env.GetContext("nonexistent")
	if ok {
		t.Error("expected not found for nonexistent key")
	}
}

func TestEnvironment_GetContextString(t *testing.T) {
	env := New(context.Background(), nil, 1).WithContext("str", "hello")

	result := env.GetContextString("str")
	if result != "hello" {
		t.Errorf("expected 'hello', got %s", result)
	}

	// Non-existent key
	result = env.GetContextString("nonexistent")
	if result != "" {
		t.Errorf("expected empty string, got %s", result)
	}
}

func TestEnvironment_GetContextString_NonString(t *testing.T) {
	env := New(context.Background(), nil, 1).WithContext("num", 42)

	result := env.GetContextString("num")
	if result != "" {
		t.Errorf("expected empty string for non-string value, got %s", result)
	}
}

func TestEnvironment_GetContextInt(t *testing.T) {
	env := New(context.Background(), nil, 1).WithContext("num", 42)

	result := env.GetContextInt("num")
	if result != 42 {
		t.Errorf("expected 42, got %d", result)
	}

	// Non-existent key
	result = env.GetContextInt("nonexistent")
	if result != 0 {
		t.Errorf("expected 0, got %d", result)
	}
}

func TestEnvironment_GetContextInt_Int64(t *testing.T) {
	env := New(context.Background(), nil, 1).WithContext("num64", int64(100))

	result := env.GetContextInt("num64")
	if result != 100 {
		t.Errorf("expected 100, got %d", result)
	}
}

func TestEnvironment_GetContextInt_NonInt(t *testing.T) {
	env := New(context.Background(), nil, 1).WithContext("str", "hello")

	result := env.GetContextInt("str")
	if result != 0 {
		t.Errorf("expected 0 for non-int value, got %d", result)
	}
}

func TestEnvironment_GetContextBool(t *testing.T) {
	env := New(context.Background(), nil, 1).WithContext("flag", true)

	result := env.GetContextBool("flag")
	if !result {
		t.Error("expected true")
	}

	// Non-existent key
	result = env.GetContextBool("nonexistent")
	if result {
		t.Error("expected false for nonexistent key")
	}
}

func TestEnvironment_GetContextBool_NonBool(t *testing.T) {
	env := New(context.Background(), nil, 1).WithContext("str", "true")

	result := env.GetContextBool("str")
	if result {
		t.Error("expected false for non-bool value")
	}
}

func TestEnvironment_SetRegistry(t *testing.T) {
	env := New(context.Background(), nil, 1)
	registry := "mock_registry"

	env.SetRegistry(registry)

	if env.Registry() != registry {
		t.Error("expected registry to be set")
	}
}

func TestEnvironment_SetCache(t *testing.T) {
	env := New(context.Background(), nil, 1)
	cache := "mock_cache"

	env.SetCache(cache)

	if env.Cache() != cache {
		t.Error("expected cache to be set")
	}
}

func TestEnvironment_Clone_Isolation(t *testing.T) {
	env := New(context.Background(), nil, 1).WithContext("key1", "value1")
	cloned := env.WithContext("key2", "value2")

	// Original should not have key2
	_, ok := env.GetContext("key2")
	if ok {
		t.Error("original should not have key2 after clone modification")
	}

	// Cloned should have both
	_, ok1 := cloned.GetContext("key1")
	_, ok2 := cloned.GetContext("key2")
	if !ok1 || !ok2 {
		t.Error("cloned should have both keys")
	}
}

func TestFromContext_NotFound(t *testing.T) {
	ctx := context.Background()
	env, ok := FromContext(ctx)

	if ok {
		t.Error("expected not found for empty context")
	}
	if env != nil {
		t.Error("expected nil environment")
	}
}

func TestWithEnv_FromContext(t *testing.T) {
	env := New(context.Background(), nil, 42)
	ctx := WithEnv(context.Background(), env)

	retrieved, ok := FromContext(ctx)
	if !ok {
		t.Error("expected to find environment in context")
	}
	if retrieved.UID() != 42 {
		t.Errorf("expected UID 42, got %d", retrieved.UID())
	}
}

func TestContextKey_Constants(t *testing.T) {
	// Verify context key constants exist
	if KeyUID != "uid" {
		t.Errorf("expected KeyUID = 'uid', got %s", KeyUID)
	}
	if KeyCompany != "company" {
		t.Errorf("expected KeyCompany = 'company', got %s", KeyCompany)
	}
	if KeyLang != "lang" {
		t.Errorf("expected KeyLang = 'lang', got %s", KeyLang)
	}
	if KeySU != "su" {
		t.Errorf("expected KeySU = 'su', got %s", KeySU)
	}
}

func TestEnvironment_Chaining(t *testing.T) {
	env := New(context.Background(), nil, 1).
		WithUser(2).
		WithCompany(3).
		WithLang("de_DE").
		WithContext("key", "value").
		Sudo()

	if env.UID() != 2 {
		t.Errorf("expected UID 2, got %d", env.UID())
	}
	if env.Company() != 3 {
		t.Errorf("expected Company 3, got %d", env.Company())
	}
	if env.Lang() != "de_DE" {
		t.Errorf("expected Lang 'de_DE', got %s", env.Lang())
	}
	if !env.IsSuperuser() {
		t.Error("expected superuser mode")
	}
	val, ok := env.GetContext("key")
	if !ok || val != "value" {
		t.Error("expected context key=value")
	}
}

func TestEnvironment_ConcurrentAccess(t *testing.T) {
	env := New(context.Background(), nil, 1)

	done := make(chan bool)

	// Writer goroutine
	go func() {
		for i := 0; i < 100; i++ {
			env.SetRegistry(i)
			env.SetCache(i)
		}
		done <- true
	}()

	// Reader goroutine
	go func() {
		for i := 0; i < 100; i++ {
			env.Registry()
			env.Cache()
			env.GetContext("key")
		}
		done <- true
	}()

	<-done
	<-done
	// Test passes if no race condition panics occur
}
