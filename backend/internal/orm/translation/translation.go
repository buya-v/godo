package translation

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/i18n"
	"github.com/buya-v/godo/internal/orm/env"
)

// TranslateFields translates translatable fields in records using batch queries.
func TranslateFields(ctx context.Context, dbPool *db.Pool, model string, records []map[string]interface{}, lang string) error {
	if lang == "" || lang == "en_US" {
		return nil
	}

	// Get language from environment if not provided
	if lang == "" {
		envObj, hasEnv := env.FromContext(ctx)
		if hasEnv {
			lang = envObj.Lang()
		}
		if lang == "" {
			lang = "en_US"
		}
	}

	if lang == "en_US" {
		return nil
	}

	// Phase 1: Collect all translation keys needed
	type fieldRef struct {
		recordIdx int
		fieldName string
		cacheKey  string
	}

	var allKeys []i18n.TranslationKey
	var refs []fieldRef

	for idx, record := range records {
		var recordID int64
		if idVal, ok := record["id"]; ok {
			switch v := idVal.(type) {
			case int64:
				recordID = v
			case int:
				recordID = int64(v)
			case float64:
				recordID = int64(v)
			}
		}

		for fieldName, fieldValue := range record {
			if fieldName == "id" {
				continue
			}
			if _, ok := fieldValue.(string); ok && fieldValue.(string) != "" {
				resIDInt := int(recordID)
				key := i18n.TranslationKey{
					Name:  fmt.Sprintf("%s,%s", model, fieldName),
					ResID: &resIDInt,
				}
				cacheKey := fmt.Sprintf("%s,%s:%d", model, fieldName, resIDInt)
				allKeys = append(allKeys, key)
				refs = append(refs, fieldRef{recordIdx: idx, fieldName: fieldName, cacheKey: cacheKey})
			}
		}
	}

	if len(allKeys) == 0 {
		return nil
	}

	// Phase 2: Batch-fetch all translations in minimal queries
	translator := i18n.NewTranslator(dbPool)
	translations, err := translator.GetTranslationsBatch(ctx, allKeys, lang)
	if err != nil {
		return fmt.Errorf("failed to batch-load translations: %w", err)
	}

	// Phase 3: Apply translations to records
	for _, ref := range refs {
		if translated, ok := translations[ref.cacheKey]; ok {
			original := records[ref.recordIdx][ref.fieldName].(string)
			if translated != original {
				records[ref.recordIdx][ref.fieldName] = translated
			}
		}
	}

	return nil
}

// SaveTranslations saves translations for fields in a record
func SaveTranslations(ctx context.Context, dbPool *db.Pool, model string, recordID int64, values map[string]interface{}, lang string) error {
	if lang == "" || lang == "en_US" {
		// No translation needed for default language
		return nil
	}

	translator := i18n.NewTranslator(dbPool)

	for fieldName, fieldValue := range values {
		// Only save translations for string values
		if strValue, ok := fieldValue.(string); ok && strValue != "" {
			resIDInt := int(recordID)
			key := i18n.TranslationKey{
				Name:  fmt.Sprintf("%s,%s", model, fieldName),
				ResID: &resIDInt,
			}

			if err := translator.SetTranslation(ctx, key, lang, strValue); err != nil {
				return fmt.Errorf("failed to save translation for %s.%s: %w", model, fieldName, err)
			}
		}
	}

	return nil
}

