package translation

import (
	"context"
	"testing"

	"godo/internal/i18n"
	"godo/internal/testutil"
)

func TestTranslateFields(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	// Create a translator and set up a translation
	translator := i18n.NewTranslator(dbPool)
	key := i18n.TranslationKey{
		Name:  "res.partner,name",
		ResID: func() *int { id := 1; return &id }(),
	}

	// Set French translation
	if err := translator.SetTranslation(ctx, key, "fr_FR", "Partenaire"); err != nil {
		t.Fatalf("Failed to set translation: %v", err)
	}

	// Create test records
	records := []map[string]interface{}{
		{
			"id":   int64(1),
			"name": "Partner",
		},
	}

	// Translate fields
	if err := TranslateFields(ctx, dbPool, "res.partner", records, "fr_FR"); err != nil {
		t.Fatalf("Failed to translate fields: %v", err)
	}

	// Verify translation
	if records[0]["name"] != "Partenaire" {
		t.Errorf("Expected 'Partenaire', got '%v'", records[0]["name"])
	}
}

func TestTranslateFields_DefaultLanguage(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	records := []map[string]interface{}{
		{
			"id":   int64(1),
			"name": "Partner",
		},
	}

	// Translate with default language (should not change)
	originalName := records[0]["name"]
	if err := TranslateFields(ctx, dbPool, "res.partner", records, "en_US"); err != nil {
		t.Fatalf("Failed to translate fields: %v", err)
	}

	// Verify no change
	if records[0]["name"] != originalName {
		t.Errorf("Expected no change for default language, got '%v'", records[0]["name"])
	}
}

func TestSaveTranslations(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	values := map[string]interface{}{
		"name": "Partner",
	}

	// Save French translation
	if err := SaveTranslations(ctx, dbPool, "res.partner", 1, values, "fr_FR"); err != nil {
		t.Fatalf("Failed to save translations: %v", err)
	}

	// Verify translation was saved
	translator := i18n.NewTranslator(dbPool)
	key := i18n.TranslationKey{
		Name:  "res.partner,name",
		ResID: func() *int { id := 1; return &id }(),
	}

	translated, err := translator.GetTranslation(ctx, key, "fr_FR", "Partner")
	if err != nil {
		t.Fatalf("Failed to get translation: %v", err)
	}

	if translated != "Partner" {
		t.Errorf("Expected 'Partner', got '%s'", translated)
	}
}

func TestSaveTranslations_DefaultLanguage(t *testing.T) {
	ctx := context.Background()
	dbPool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, dbPool)

	values := map[string]interface{}{
		"name": "Partner",
	}

	// Save with default language (should not save translation)
	if err := SaveTranslations(ctx, dbPool, "res.partner", 1, values, "en_US"); err != nil {
		t.Fatalf("Failed to save translations: %v", err)
	}

	// Verify no translation was saved (should return fallback)
	translator := i18n.NewTranslator(dbPool)
	key := i18n.TranslationKey{
		Name:  "res.partner,name",
		ResID: func() *int { id := 1; return &id }(),
	}

	translated, err := translator.GetTranslation(ctx, key, "en_US", "Partner")
	if err != nil {
		t.Fatalf("Failed to get translation: %v", err)
	}

	// Should return fallback since no translation was saved
	if translated != "Partner" {
		t.Errorf("Expected 'Partner' (fallback), got '%s'", translated)
	}
}

