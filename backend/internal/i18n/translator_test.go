package i18n

import (
	"context"
	"fmt"
	"os"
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
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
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
