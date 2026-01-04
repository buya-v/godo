package i18n

import (
	"testing"
)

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
