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
	if env.tz != "UTC" {
		t.Errorf("expected tz 'UTC', got %s", env.tz)
	}
	if env.context == nil {
		t.Error("expected context map to be initialized")
	}
	if got := env.GetContextString(string(KeyTZ)); got != "UTC" {
		t.Errorf("expected context tz 'UTC', got %s", got)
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
	if env.Organisation() != 0 {
		t.Errorf("expected Company 0, got %d", env.Organisation())
	}
}

func TestEnvironment_Lang(t *testing.T) {
	env := New(context.Background(), nil, 1)
	if env.Lang() != "en_US" {
		t.Errorf("expected Lang 'en_US', got %s", env.Lang())
	}
}

func TestEnvironment_Tz(t *testing.T) {
	env := New(context.Background(), nil, 1)
	if env.Tz() != "UTC" {
		t.Errorf("expected Tz 'UTC', got %s", env.Tz())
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
	if got := newEnv.GetContextInt(string(KeyUID)); got != 99 {
		t.Errorf("expected context uid 99, got %d", got)
	}
}

func TestEnvironment_WithCompany(t *testing.T) {
	env := New(context.Background(), nil, 1)
	newEnv := env.WithOrganisation(5)

	// Original should be unchanged
	if env.Organisation() != 0 {
		t.Error("original environment should be unchanged")
	}
	// New should have new company
	if newEnv.Organisation() != 5 {
		t.Errorf("expected new Company 5, got %d", newEnv.Organisation())
	}
	if got := newEnv.GetContextInt(string(KeyOrganisation)); got != 5 {
		t.Errorf("expected context company 5, got %d", got)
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
	if got := newEnv.GetContextString(string(KeyLang)); got != "fr_FR" {
		t.Errorf("expected context lang fr_FR, got %s", got)
	}
}

func TestEnvironment_WithTz(t *testing.T) {
	env := New(context.Background(), nil, 1)
	newEnv := env.WithTz("Asia/Tokyo")

	// Original should be unchanged
	if env.Tz() != "UTC" {
		t.Error("original environment should be unchanged")
	}
	// New should have new tz
	if newEnv.Tz() != "Asia/Tokyo" {
		t.Errorf("expected new Tz 'Asia/Tokyo', got %s", newEnv.Tz())
	}
	if got := newEnv.GetContextString(string(KeyTZ)); got != "Asia/Tokyo" {
		t.Errorf("expected context tz Asia/Tokyo, got %s", got)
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
	if !sudoEnv.GetContextBool(string(KeySU)) {
		t.Error("sudo context should expose su=true")
	}
	if sudoEnv.UID() != 1 {
		t.Errorf("sudo without argument should retain uid, got %d", sudoEnv.UID())
	}
}

func TestEnvironment_SudoWithUser(t *testing.T) {
	env := New(context.Background(), nil, 1)
	sudoEnv := env.Sudo(42)

	if !sudoEnv.IsSuperuser() {
		t.Error("sudo(user) should be superuser")
	}
	if sudoEnv.UID() != 42 {
		t.Errorf("sudo(user) should switch uid to 42, got %d", sudoEnv.UID())
	}
	if got := sudoEnv.GetContextInt(string(KeyUID)); got != 42 {
		t.Errorf("sudo(user) context uid should be 42, got %d", got)
	}
	if got := sudoEnv.GetContextInt(string(KeyUserID)); got != 42 {
		t.Errorf("sudo(user) context user_id should be 42, got %d", got)
	}
	// Original unchanged.
	if env.IsSuperuser() || env.UID() != 1 {
		t.Errorf("original environment mutated: su=%v uid=%d", env.IsSuperuser(), env.UID())
	}
}

func TestEnvironment_WithUserDropsSuperuser(t *testing.T) {
	env := New(context.Background(), nil, 1).Sudo()
	withUser := env.WithUser(7)

	if withUser.IsSuperuser() {
		t.Error("with_user should drop superuser mode")
	}
	if withUser.UID() != 7 {
		t.Errorf("with_user uid should be 7, got %d", withUser.UID())
	}
	if withUser.GetContextBool(string(KeySU)) {
		t.Error("with_user context su should be false")
	}
	if got := withUser.GetContextInt(string(KeyUserID)); got != 7 {
		t.Errorf("with_user context user_id should be 7, got %d", got)
	}
}

func TestEnvironment_CompaniesDefaultEmpty(t *testing.T) {
	env := New(context.Background(), nil, 1)
	if companies := env.Organisations(); len(companies) != 0 {
		t.Fatalf("expected no allowed companies by default, got %v", companies)
	}
	if env.HasOrganisation(0) || env.HasOrganisation(1) {
		t.Error("empty allowed-company set should not match any company")
	}
}

func TestEnvironment_WithCompaniesDefensiveCopy(t *testing.T) {
	env := New(context.Background(), nil, 1)
	input := []int64{3, 5}
	withCompanies := env.WithOrganisations(input)

	input[0] = 99

	got := withCompanies.Organisations()
	if len(got) != 2 || got[0] != 3 || got[1] != 5 {
		t.Fatalf("allowed companies should be an isolated copy, got %v", got)
	}
	// Mutating the returned slice must not mutate the environment either.
	got[0] = 100
	if again := withCompanies.Organisations(); again[0] != 3 {
		t.Fatalf("Companies() must return a defensive copy, got %v", again)
	}
	if !withCompanies.HasOrganisation(3) || !withCompanies.HasOrganisation(5) {
		t.Error("HasCompany should report allowed companies")
	}
	if withCompanies.HasOrganisation(99) {
		t.Error("HasCompany should not report non-allowed companies")
	}
	// Original unchanged.
	if len(env.Organisations()) != 0 {
		t.Error("original environment should have no allowed companies")
	}
}

func TestEnvironment_ChainingPreservesCompanies(t *testing.T) {
	env := New(context.Background(), nil, 1).
		WithOrganisations([]int64{2, 4}).
		WithOrganisation(2).
		Sudo(2)

	if !env.HasOrganisation(2) || !env.HasOrganisation(4) {
		t.Error("chained env should retain allowed companies")
	}
	if env.Organisation() != 2 {
		t.Errorf("chained env company should be 2, got %d", env.Organisation())
	}
	if !env.IsSuperuser() {
		t.Error("chained env should be superuser")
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

func TestEnvironment_ContextReturnsDefensiveCopy(t *testing.T) {
	env := New(context.Background(), nil, 7).WithContext("feature", "enabled")
	snapshot := env.Context()
	snapshot["feature"] = "changed"
	snapshot["new_key"] = true
	if got := env.GetContextString("feature"); got != "enabled" {
		t.Fatalf("context snapshot mutated environment: %s", got)
	}
	if _, ok := env.GetContext("new_key"); ok {
		t.Fatal("context snapshot added key to environment")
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
	if KeyUserID != "user_id" {
		t.Errorf("expected KeyUserID = 'user_id', got %s", KeyUserID)
	}
	if KeyOrganisation != "company" {
		t.Errorf("expected KeyCompany = 'company', got %s", KeyOrganisation)
	}
	if KeyLang != "lang" {
		t.Errorf("expected KeyLang = 'lang', got %s", KeyLang)
	}
	if KeyTZ != "tz" {
		t.Errorf("expected KeyTZ = 'tz', got %s", KeyTZ)
	}
	if KeySU != "su" {
		t.Errorf("expected KeySU = 'su', got %s", KeySU)
	}
}

func TestEnvironment_Chaining(t *testing.T) {
	env := New(context.Background(), nil, 1).
		WithUser(2).
		WithOrganisation(3).
		WithLang("de_DE").
		WithTz("Europe/Paris").
		WithContext("key", "value").
		Sudo()

	if env.UID() != 2 {
		t.Errorf("expected UID 2, got %d", env.UID())
	}
	if env.Organisation() != 3 {
		t.Errorf("expected Company 3, got %d", env.Organisation())
	}
	if env.Lang() != "de_DE" {
		t.Errorf("expected Lang 'de_DE', got %s", env.Lang())
	}
	if env.Tz() != "Europe/Paris" {
		t.Errorf("expected Tz 'Europe/Paris', got %s", env.Tz())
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

func TestEnvironment_ReadScope(t *testing.T) {
	base := New(context.Background(), nil, 7)
	if got := base.ReadScope(); got != nil {
		t.Errorf("ReadScope with no company and no scope = %v, want nil", got)
	}

	oneCompany := base.WithOrganisation(5)
	if got := oneCompany.ReadScope(); len(got) != 1 || got[0] != 5 {
		t.Errorf("ReadScope with only a company = %v, want [5]", got)
	}

	explicit := oneCompany.WithOrganisationScope([]int64{5, 9})
	if got := explicit.ReadScope(); len(got) != 2 || got[0] != 5 || got[1] != 9 {
		t.Errorf("ReadScope with allowed_company_ids = %v, want [5 9]", got)
	}

	// The explicit scope must win over the single environment company, and be
	// independent of mutation of the caller's slice.
	input := []int64{5, 9}
	scoped := base.WithOrganisation(5).WithOrganisationScope(input)
	input[0] = 99
	if got := scoped.OrganisationScope(); len(got) != 2 || got[0] != 5 {
		t.Errorf("WithCompanyScope must copy its input, got %v", got)
	}
	if got := scoped.OrganisationScope(); got[0] == 99 {
		t.Error("CompanyScope must return a defensive copy")
	}
}

func TestEnvironment_ReadScopeFallsBackForEmptyScope(t *testing.T) {
	// An empty explicit scope leaves the single-company fallback in place; this
	// is the documented treatment of context.allowed_company_ids = [].
	env := New(context.Background(), nil, 7).WithOrganisation(5).WithOrganisationScope(nil)
	if got := env.ReadScope(); len(got) != 1 || got[0] != 5 {
		t.Errorf("ReadScope after clearing the scope = %v, want [5]", got)
	}
}

func TestEnvironment_UnscopedReadSuspendsCompanyScope(t *testing.T) {
	base := New(context.Background(), nil, 7).WithOrganisation(5).WithOrganisationScope([]int64{5, 9})
	if base.UnscopedRead() {
		t.Fatal("a fresh environment must not be marked unscoped")
	}

	unscoped := base.WithUnscopedRead()
	if !unscoped.UnscopedRead() {
		t.Fatal("WithUnscopedRead must set the marker")
	}
	if got := unscoped.ReadScope(); got != nil {
		t.Errorf("ReadScope with the unscoped marker = %v, want nil", got)
	}
	// The marker is a copy-on-write clone: the source keeps its scope.
	if base.UnscopedRead() {
		t.Error("WithUnscopedRead must not mutate the source environment")
	}
	if got := base.ReadScope(); len(got) != 2 {
		t.Errorf("source ReadScope = %v, want the original [5 9]", got)
	}
	// A later clone carries the marker too.
	if !unscoped.WithOrganisation(4).UnscopedRead() {
		t.Error("the marker must survive further clones")
	}
}
