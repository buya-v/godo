package i18n

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/db"
)

// Loader loads translation files from modules
type Loader struct {
	dbPool     db.Querier
	translator *Translator
}

// NewLoader creates a new translation loader
func NewLoader(dbPool db.Querier) *Loader {
	return &Loader{
		dbPool:     dbPool,
		translator: NewTranslator(dbPool),
	}
}

// TranslationFile represents a translation file structure
type TranslationFile struct {
	Lang         string                       `json:"lang"`
	Translations map[string]string            `json:"translations"`
	Records      map[string]map[string]string `json:"records"` // Record-specific translations
}

// LoadTranslationFile loads translations from a JSON file
func (l *Loader) LoadTranslationFile(ctx context.Context, filePath string, moduleName string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read translation file: %w", err)
	}

	// First try structured format
	var translationFile TranslationFile
	if err := json.Unmarshal(data, &translationFile); err == nil && (len(translationFile.Translations) > 0 || len(translationFile.Records) > 0) {
		lang := translationFile.Lang
		if lang == "" {
			lang = strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
		}

		// Load general translations
		for key, value := range translationFile.Translations {
			parts := strings.SplitN(key, ",", 2)
			if len(parts) != 2 {
				continue
			}

			translationKey := TranslationKey{
				Name:  key,
				ResID: nil,
			}

			if err := l.translator.SetTranslation(ctx, translationKey, lang, value); err != nil {
				return fmt.Errorf("failed to set translation for %s: %w", key, err)
			}
		}

		// Load record-specific translations
		for recordKey, translations := range translationFile.Records {
			// Record key format: "model,field,record_id"
			for fieldKey, value := range translations {
				// Field key format: "field" or "model,field"
				fullKey := recordKey
				if !strings.Contains(fieldKey, ",") {
					// If field key doesn't include model, prepend it
					parts := strings.SplitN(recordKey, ",", 2)
					if len(parts) > 0 {
						fullKey = fmt.Sprintf("%s,%s", parts[0], fieldKey)
					}
				}

				// Extract res_id from record key if present
				parts := strings.SplitN(recordKey, ",", 3)
				var resID *int
				if len(parts) == 3 {
					if parsedID, err := strconv.Atoi(parts[2]); err == nil {
						resID = &parsedID
					}
				}

				translationKey := TranslationKey{
					Name:  fullKey,
					ResID: resID,
				}

				if err := l.translator.SetTranslation(ctx, translationKey, lang, value); err != nil {
					return fmt.Errorf("failed to set record translation for %s: %w", fullKey, err)
				}
			}
		}

		return nil
	}

	// Try flat map format
	var flatMap map[string]string
	if err := json.Unmarshal(data, &flatMap); err != nil {
		return fmt.Errorf("failed to parse translation file: %w", err)
	}

	lang := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	for key, value := range flatMap {
		translationKey := TranslationKey{
			Name:  key,
			ResID: nil,
		}

		if err := l.translator.SetTranslation(ctx, translationKey, lang, value); err != nil {
			return fmt.Errorf("failed to set translation for %s: %w", key, err)
		}
	}

	return nil
}

// LoadModuleTranslations loads all translation files from a module
func (l *Loader) LoadModuleTranslations(ctx context.Context, modulePath string, moduleName string) error {
	i18nPath := filepath.Join(modulePath, "i18n")

	// Check if i18n directory exists
	if _, err := os.Stat(i18nPath); os.IsNotExist(err) {
		return nil // No translations, that's fine
	}

	// Find all JSON files in i18n directory
	pattern := filepath.Join(i18nPath, "*.json")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("failed to glob translation files: %w", err)
	}

	// Load each translation file
	for _, filePath := range matches {
		if err := l.LoadTranslationFile(ctx, filePath, moduleName); err != nil {
			return fmt.Errorf("failed to load translation file %s: %w", filePath, err)
		}
	}

	return nil
}
