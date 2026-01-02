package translation

import (
	"context"
	"fmt"

	"godo/internal/db"
	"godo/internal/i18n"
	"godo/internal/orm/env"
)

// TranslateFields translates translatable fields in records
func TranslateFields(ctx context.Context, dbPool *db.Pool, model string, records []map[string]interface{}, lang string) error {
	if lang == "" || lang == "en_US" {
		// No translation needed for default language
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

	translator := i18n.NewTranslator(dbPool)

	for _, record := range records {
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

		// Translate each field that might be translatable
		// We'll check the registry to see which fields are translatable
		// For now, translate all string fields that have values
		for fieldName, fieldValue := range record {
			if fieldName == "id" {
				continue
			}

			// Only translate string values
			if strValue, ok := fieldValue.(string); ok && strValue != "" {
				resIDInt := int(recordID)
				key := i18n.TranslationKey{
					Name:  fmt.Sprintf("%s,%s", model, fieldName),
					ResID: &resIDInt,
				}

				translated, err := translator.GetTranslation(ctx, key, lang, strValue)
				if err == nil && translated != strValue {
					record[fieldName] = translated
				}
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

