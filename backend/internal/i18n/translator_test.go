package i18n

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
)

// setupTestDB creates a test database connection
func setupTestDB(t *testing.T) *db.Pool {
	t.Helper()

	ctx := context.Background()

	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		host = "localhost"
	}

	port := 5433 // Default to docker-compose postgres_test port
	if portStr := os.Getenv("TEST_DB_PORT"); portStr != "" {
		fmt.Sscanf(portStr, "%d", &port)
	}

	user := os.Getenv("TEST_DB_USER")
	if user == "" {
		user = "godo"
	}

	password := os.Getenv("TEST_DB_PASSWORD")
	if password == "" {
		password = "godo"
	}

	dbName := os.Getenv("TEST_DB_NAME")
	if dbName == "" {
		dbName = "godo_test"
	}

	config := &db.Config{
		Host:            host,
		Port:            port,
		User:            user,
		Password:        password,
		Name:            dbName,
		SSLMode:         "disable",
		MaxConnections:  5,
		MaxIdleConns:    2,
		ConnMaxLifetime: 5 * time.Minute,
	}

	pool, err := db.NewPool(ctx, config)
	if err != nil {
		t.Logf("Could not connect to test database: %v", err)
		return nil
	}

	// Ensure ir_translation table exists
	_, _ = pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS ir_translation (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			lang VARCHAR(10) NOT NULL,
			type VARCHAR(50),
			res_id INTEGER,
			src TEXT,
			value TEXT,
			state VARCHAR(50) DEFAULT 'translated',
			module VARCHAR(255),
			comments TEXT,
			create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(name, res_id, lang)
		)
	`)

	return pool
}

func TestNewTranslator(t *testing.T) {
	tr := NewTranslator(nil)

	if tr == nil {
		t.Fatal("expected non-nil translator")
	}
	if tr.cache == nil {
		t.Error("expected cache to be initialized")
	}
}

func TestTranslator_ClearCache(t *testing.T) {
	tr := NewTranslator(nil)

	// Add some cache entries
	tr.updateCache("key1", "en_US", "value1")
	tr.updateCache("key2", "fr_FR", "value2")

	if len(tr.cache) != 2 {
		t.Errorf("expected 2 cache entries, got %d", len(tr.cache))
	}

	tr.ClearCache()

	if len(tr.cache) != 0 {
		t.Errorf("expected empty cache after clear, got %d entries", len(tr.cache))
	}
}

func TestTranslator_buildCacheKey(t *testing.T) {
	tr := NewTranslator(nil)

	tests := []struct {
		name     string
		keyName  string
		resID    *int
		expected string
	}{
		{
			name:     "without res_id",
			keyName:  "res.partner,name",
			resID:    nil,
			expected: "res.partner,name",
		},
		{
			name:     "with res_id",
			keyName:  "res.partner,name",
			resID:    intPtr(42),
			expected: "res.partner,name:42",
		},
		{
			name:     "with zero res_id",
			keyName:  "res.partner,name",
			resID:    intPtr(0),
			expected: "res.partner,name:0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tr.buildCacheKey(tt.keyName, tt.resID)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestTranslator_updateCache(t *testing.T) {
	tr := NewTranslator(nil)

	// Update cache for first key and language
	tr.updateCache("key1", "en_US", "Hello")

	// Verify entry was created
	if tr.cache["key1"] == nil {
		t.Fatal("expected cache entry for key1")
	}
	if tr.cache["key1"]["en_US"] != "Hello" {
		t.Errorf("expected 'Hello', got %s", tr.cache["key1"]["en_US"])
	}

	// Add another language to same key
	tr.updateCache("key1", "fr_FR", "Bonjour")

	if tr.cache["key1"]["fr_FR"] != "Bonjour" {
		t.Errorf("expected 'Bonjour', got %s", tr.cache["key1"]["fr_FR"])
	}

	// Original should still be there
	if tr.cache["key1"]["en_US"] != "Hello" {
		t.Errorf("expected 'Hello' to still exist, got %s", tr.cache["key1"]["en_US"])
	}

	// Update existing entry
	tr.updateCache("key1", "en_US", "Hi")

	if tr.cache["key1"]["en_US"] != "Hi" {
		t.Errorf("expected 'Hi' after update, got %s", tr.cache["key1"]["en_US"])
	}
}

func TestTranslator_CacheIsolation(t *testing.T) {
	tr := NewTranslator(nil)

	// Add entries for different keys
	tr.updateCache("model1,field1", "en_US", "Value 1")
	tr.updateCache("model2,field2", "en_US", "Value 2")
	tr.updateCache("model1,field1:10", "en_US", "Value 3")

	// Verify isolation
	if tr.cache["model1,field1"]["en_US"] != "Value 1" {
		t.Error("cache entries should be isolated by key")
	}
	if tr.cache["model2,field2"]["en_US"] != "Value 2" {
		t.Error("cache entries should be isolated by key")
	}
	if tr.cache["model1,field1:10"]["en_US"] != "Value 3" {
		t.Error("cache entries with res_id should be separate")
	}
}

func TestTranslationKey(t *testing.T) {
	// Test TranslationKey struct
	key1 := TranslationKey{
		Name:  "res.partner,name",
		ResID: nil,
	}

	if key1.Name != "res.partner,name" {
		t.Errorf("expected name 'res.partner,name', got %s", key1.Name)
	}
	if key1.ResID != nil {
		t.Error("expected ResID to be nil")
	}

	resID := 42
	key2 := TranslationKey{
		Name:  "res.partner,name",
		ResID: &resID,
	}

	if *key2.ResID != 42 {
		t.Errorf("expected ResID 42, got %d", *key2.ResID)
	}
}

func TestTranslator_MultipleCacheClears(t *testing.T) {
	tr := NewTranslator(nil)

	// Clear empty cache should not panic
	tr.ClearCache()
	tr.ClearCache()

	// Add and clear
	tr.updateCache("key", "lang", "value")
	tr.ClearCache()

	// Cache should be functional after clear
	tr.updateCache("new_key", "new_lang", "new_value")

	if tr.cache["new_key"]["new_lang"] != "new_value" {
		t.Error("cache should be functional after clear")
	}
}

func TestTranslator_EmptyStrings(t *testing.T) {
	tr := NewTranslator(nil)

	// Empty key name
	tr.updateCache("", "en_US", "value")
	if tr.cache[""]["en_US"] != "value" {
		t.Error("should handle empty key name")
	}

	// Empty language
	tr.updateCache("key", "", "value")
	if tr.cache["key"][""] != "value" {
		t.Error("should handle empty language")
	}

	// Empty value
	tr.updateCache("key2", "en_US", "")
	if tr.cache["key2"]["en_US"] != "" {
		t.Error("should handle empty value")
	}
}

// Helper function to create int pointer
func intPtr(i int) *int {
	return &i
}

func TestJoinStrings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		strs     []string
		sep      string
		expected string
	}{
		{"empty slice", []string{}, " OR ", ""},
		{"single element", []string{"a"}, " OR ", "a"},
		{"two elements", []string{"a", "b"}, " OR ", "a OR b"},
		{"three elements", []string{"x", "y", "z"}, ", ", "x, y, z"},
		{"empty separator", []string{"a", "b"}, "", "ab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := joinStrings(tt.strs, tt.sep)
			if result != tt.expected {
				t.Errorf("joinStrings(%v, %q) = %q, want %q", tt.strs, tt.sep, result, tt.expected)
			}
		})
	}
}

func TestGetSupportedLocales(t *testing.T) {
	t.Parallel()
	locales := GetSupportedLocales()
	if len(locales) == 0 {
		t.Fatal("Expected at least one supported locale")
	}
	if len(locales) != len(DefaultLocales) {
		t.Errorf("Expected %d locales, got %d", len(DefaultLocales), len(locales))
	}
}

func TestNewLoader(t *testing.T) {
	t.Parallel()
	loader := NewLoader(nil)
	if loader == nil {
		t.Fatal("Expected non-nil loader")
	}
	if loader.translator == nil {
		t.Error("Expected translator to be initialized")
	}
}

func TestLoader_LoadModuleTranslations_NoI18nDir(t *testing.T) {
	t.Parallel()
	loader := NewLoader(nil)
	ctx := context.Background()

	// Non-existent directory - should return nil (no error)
	err := loader.LoadModuleTranslations(ctx, "/nonexistent/path", "test_module")
	if err != nil {
		t.Errorf("Expected nil error for missing i18n dir, got: %v", err)
	}
}

func TestLoader_LoadTranslationFile_InvalidJSON(t *testing.T) {
	t.Parallel()
	loader := NewLoader(nil)
	ctx := context.Background()

	// Create a temp file with invalid JSON
	tmpDir := t.TempDir()
	tmpFile := tmpDir + "/bad.json"
	os.WriteFile(tmpFile, []byte("not json"), 0644)

	err := loader.LoadTranslationFile(ctx, tmpFile, "test_module")
	if err == nil {
		t.Error("Expected error for invalid JSON")
	}
}

func TestLoader_LoadTranslationFile_FileNotFound(t *testing.T) {
	t.Parallel()
	loader := NewLoader(nil)
	ctx := context.Background()

	err := loader.LoadTranslationFile(ctx, "/nonexistent/file.json", "test_module")
	if err == nil {
		t.Error("Expected error for missing file")
	}
}

func TestTranslator_GetTranslationsBatch_Empty(t *testing.T) {
	t.Parallel()
	tr := NewTranslator(nil)
	ctx := context.Background()

	results, err := tr.GetTranslationsBatch(ctx, []TranslationKey{}, "en_US")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("Expected empty results, got %d", len(results))
	}
}

func TestTranslator_GetTranslationsBatch_CacheHit(t *testing.T) {
	t.Parallel()
	tr := NewTranslator(nil)
	ctx := context.Background()

	// Pre-populate cache
	tr.updateCache("model,field", "fr_FR", "Cached")

	keys := []TranslationKey{{Name: "model,field", ResID: nil}}
	results, err := tr.GetTranslationsBatch(ctx, keys, "fr_FR")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if results["model,field"] != "Cached" {
		t.Errorf("Expected 'Cached', got %q", results["model,field"])
	}
}

func TestTranslator_GetTranslation_DefaultLang(t *testing.T) {
	t.Parallel()
	tr := NewTranslator(nil)

	// Pre-populate cache for en_US
	tr.updateCache("key", "en_US", "Value")

	key := TranslationKey{Name: "key", ResID: nil}
	// Empty lang should default to en_US
	value, err := tr.GetTranslation(context.Background(), key, "", "fallback")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if value != "Value" {
		t.Errorf("Expected 'Value' from cache with default lang, got %q", value)
	}
}

// DB-dependent tests
func TestTranslator_GetTranslation_WithDB(t *testing.T) {
	pool := setupTestDB(t)
	if pool == nil {
		t.Skip("Skipping DB test - no database connection")
	}
	defer pool.Close()

	tr := NewTranslator(pool)
	ctx := context.Background()

	// Set a translation
	key := TranslationKey{Name: "test.model,name", ResID: nil}
	err := tr.SetTranslation(ctx, key, "fr_FR", "Nom")
	if err != nil {
		t.Fatalf("failed to set translation: %v", err)
	}

	// Get the translation
	value, err := tr.GetTranslation(ctx, key, "fr_FR", "Name")
	if err != nil {
		t.Fatalf("failed to get translation: %v", err)
	}
	if value != "Nom" {
		t.Errorf("expected 'Nom', got '%s'", value)
	}

	// Get translation for non-existent language (should return fallback)
	value, err = tr.GetTranslation(ctx, key, "de_DE", "Name")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if value != "Name" {
		t.Errorf("expected fallback 'Name', got '%s'", value)
	}
}

func TestTranslator_GetTranslation_CacheHit(t *testing.T) {
	pool := setupTestDB(t)
	if pool == nil {
		t.Skip("Skipping DB test - no database connection")
	}
	defer pool.Close()

	tr := NewTranslator(pool)
	ctx := context.Background()

	// Pre-populate cache
	tr.updateCache("cached.model,field", "en_US", "Cached Value")

	// Get from cache (should not hit DB)
	key := TranslationKey{Name: "cached.model,field", ResID: nil}
	value, err := tr.GetTranslation(ctx, key, "en_US", "Fallback")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if value != "Cached Value" {
		t.Errorf("expected 'Cached Value', got '%s'", value)
	}
}

func TestTranslator_Translate(t *testing.T) {
	pool := setupTestDB(t)
	if pool == nil {
		t.Skip("Skipping DB test - no database connection")
	}
	defer pool.Close()

	tr := NewTranslator(pool)
	ctx := context.Background()

	// Translation for en_US should return original value
	value, err := tr.Translate(ctx, "res.partner", "name", "John", "en_US", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if value != "John" {
		t.Errorf("expected 'John' for en_US, got '%s'", value)
	}

	// Translation for empty language should return original value
	value, err = tr.Translate(ctx, "res.partner", "name", "John", "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if value != "John" {
		t.Errorf("expected 'John' for empty lang, got '%s'", value)
	}
}

func TestTranslator_SetTranslation_WithResID(t *testing.T) {
	pool := setupTestDB(t)
	if pool == nil {
		t.Skip("Skipping DB test - no database connection")
	}
	defer pool.Close()

	tr := NewTranslator(pool)
	ctx := context.Background()

	resID := 123
	key := TranslationKey{Name: "res.partner,name", ResID: &resID}

	// Set translation with res_id
	err := tr.SetTranslation(ctx, key, "es_ES", "Juan")
	if err != nil {
		t.Fatalf("failed to set translation with res_id: %v", err)
	}

	// Verify it's cached
	cacheKey := tr.buildCacheKey(key.Name, key.ResID)
	if tr.cache[cacheKey]["es_ES"] != "Juan" {
		t.Errorf("expected cache to contain 'Juan', got '%s'", tr.cache[cacheKey]["es_ES"])
	}
}

func TestTranslator_SetTranslation_EmptyLang(t *testing.T) {
	pool := setupTestDB(t)
	if pool == nil {
		t.Skip("Skipping DB test - no database connection")
	}
	defer pool.Close()

	tr := NewTranslator(pool)
	ctx := context.Background()

	key := TranslationKey{Name: "test.empty.lang", ResID: nil}

	// Set translation with empty lang (should default to en_US)
	err := tr.SetTranslation(ctx, key, "", "Default Value")
	if err != nil {
		t.Fatalf("failed to set translation with empty lang: %v", err)
	}
}

func TestTranslator_LoadTranslations(t *testing.T) {
	pool := setupTestDB(t)
	if pool == nil {
		t.Skip("Skipping DB test - no database connection")
	}
	defer pool.Close()

	tr := NewTranslator(pool)
	ctx := context.Background()

	// Set some translations first
	key1 := TranslationKey{Name: "load.test,field1", ResID: nil}
	tr.SetTranslation(ctx, key1, "pt_BR", "Valor 1")

	key2 := TranslationKey{Name: "load.test,field2", ResID: nil}
	tr.SetTranslation(ctx, key2, "pt_BR", "Valor 2")

	// Clear cache
	tr.ClearCache()

	// Load translations
	err := tr.LoadTranslations(ctx, "pt_BR")
	if err != nil {
		t.Fatalf("failed to load translations: %v", err)
	}

	// Verify cache was populated
	if tr.cache["load.test,field1"]["pt_BR"] != "Valor 1" {
		t.Error("expected cache to be populated with field1")
	}
}

func TestLoader_LoadModuleTranslations_WithFiles(t *testing.T) {
	pool := setupTestDB(t)
	if pool == nil {
		t.Skip("Skipping DB test - no database connection")
	}
	defer pool.Close()

	loader := NewLoader(pool)
	ctx := context.Background()

	// Create a temp directory with an i18n file
	tmpDir := t.TempDir()
	i18nFile := filepath.Join(tmpDir, "i18n", "en_US.json")
	os.MkdirAll(filepath.Dir(i18nFile), 0755)
	os.WriteFile(i18nFile, []byte(`{"res.partner,name": "Partner Name"}`), 0644)

	// Load translations
	err := loader.LoadModuleTranslations(ctx, tmpDir, "test_module")
	if err != nil {
		t.Fatalf("failed to load module translations: %v", err)
	}

	// Verify translation is loaded
	tr := loader.translator
	value, err := tr.GetTranslation(ctx, TranslationKey{Name: "res.partner,name"}, "en_US", "Fallback")
	if err != nil {
		t.Fatalf("failed to get translation: %v", err)
	}
	if value != "Partner Name" {
		t.Errorf("expected 'Partner Name', got '%s'", value)
	}
}

func TestTranslator_GetAvailableLanguages(t *testing.T) {
	pool := setupTestDB(t)
	if pool == nil {
		t.Skip("Skipping DB test - no database connection")
	}
	defer pool.Close()

	tr := NewTranslator(pool)
	ctx := context.Background()

	// Set translations in different languages
	key := TranslationKey{Name: "lang.test,field", ResID: nil}
	tr.SetTranslation(ctx, key, "en_US", "English")
	tr.SetTranslation(ctx, key, "fr_FR", "French")
	tr.SetTranslation(ctx, key, "de_DE", "German")

	// Get available languages
	langs, err := tr.GetAvailableLanguages(ctx)
	if err != nil {
		t.Fatalf("failed to get available languages: %v", err)
	}

	if len(langs) < 3 {
		t.Errorf("expected at least 3 languages, got %d", len(langs))
	}
}

func TestTranslator_GetTranslation_ModelFallback(t *testing.T) {
	t.Parallel()
	tr := NewTranslator(nil)
	ctx := context.Background()

	// Populate model-level translation
	tr.updateCache("res.partner,name", "fr_FR", "Nom du partenaire")

	// Query with res_id that has no record-specific translation
	resID := 42
	key := TranslationKey{Name: "res.partner,name", ResID: &resID}

	val, err := tr.GetTranslation(ctx, key, "fr_FR", "Fallback")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "Nom du partenaire" {
		t.Errorf("expected model fallback 'Nom du partenaire', got %q", val)
	}
}

func TestTranslator_GetTranslation_LanguageFallback_DialectToBase(t *testing.T) {
	t.Parallel()
	tr := NewTranslator(nil)
	ctx := context.Background()

	// Base language "fr" cached
	tr.updateCache("res.partner,name", "fr", "Nom")

	key := TranslationKey{Name: "res.partner,name", ResID: nil}
	// Requesting dialect "fr_CA"
	val, err := tr.GetTranslation(ctx, key, "fr_CA", "Fallback")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "Nom" {
		t.Errorf("expected base language fallback 'Nom', got %q", val)
	}
}

func TestTranslator_GetTranslation_LanguageFallback_BaseToDialect(t *testing.T) {
	t.Parallel()
	tr := NewTranslator(nil)
	ctx := context.Background()

	// Dialect "fr_FR" cached
	tr.updateCache("res.partner,name", "fr_FR", "Nom")

	key := TranslationKey{Name: "res.partner,name", ResID: nil}
	// Requesting base language "fr"
	val, err := tr.GetTranslation(ctx, key, "fr", "Fallback")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "Nom" {
		t.Errorf("expected dialect fallback 'Nom', got %q", val)
	}
}

func TestTranslator_GetTranslation_DefaultLangFallback(t *testing.T) {
	t.Parallel()
	tr := NewTranslator(nil)
	ctx := context.Background()

	// "en_US" cached
	tr.updateCache("res.partner,name", "en_US", "Partner Name")

	key := TranslationKey{Name: "res.partner,name", ResID: nil}
	// Requesting non-existent language "ja_JP"
	val, err := tr.GetTranslation(ctx, key, "ja_JP", "Fallback")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "Partner Name" {
		t.Errorf("expected default lang fallback 'Partner Name', got %q", val)
	}
}

func TestTranslator_GetTranslationsBatch_ModelFallback(t *testing.T) {
	t.Parallel()
	tr := NewTranslator(nil)
	ctx := context.Background()

	// Populate model-level translation in cache
	tr.updateCache("res.partner,name", "de_DE", "Partnername")

	resID1 := 10
	resID2 := 20
	keys := []TranslationKey{
		{Name: "res.partner,name", ResID: &resID1},
		{Name: "res.partner,name", ResID: &resID2},
	}

	results, err := tr.GetTranslationsBatch(ctx, keys, "de_DE")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if results["res.partner,name:10"] != "Partnername" {
		t.Errorf("expected 'Partnername' for res_id:10, got %q", results["res.partner,name:10"])
	}
	if results["res.partner,name:20"] != "Partnername" {
		t.Errorf("expected 'Partnername' for res_id:20, got %q", results["res.partner,name:20"])
	}
}

func TestTranslator_GetTranslationsBatch_LanguageFallback(t *testing.T) {
	t.Parallel()
	tr := NewTranslator(nil)
	ctx := context.Background()

	tr.updateCache("res.partner,street", "en_US", "Street Address")

	keys := []TranslationKey{
		{Name: "res.partner,street", ResID: nil},
	}

	results, err := tr.GetTranslationsBatch(ctx, keys, "es_ES")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if results["res.partner,street"] != "Street Address" {
		t.Errorf("expected 'Street Address' fallback, got %q", results["res.partner,street"])
	}
}

func TestTranslator_NilDB_Operations(t *testing.T) {
	t.Parallel()
	tr := NewTranslator(nil)
	ctx := context.Background()

	// Set translation without DB should update cache and return nil
	key := TranslationKey{Name: "test,field", ResID: nil}
	err := tr.SetTranslation(ctx, key, "en_US", "Test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Load translations without DB
	err = tr.LoadTranslations(ctx, "en_US")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Get available languages without DB
	langs, err := tr.GetAvailableLanguages(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(langs) == 0 {
		t.Error("expected at least default language")
	}
}
