package i18n

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
)

// Translator provides internationalization functionality
type Translator struct {
	dbPool db.Querier
	cache  map[string]map[string]string // Cache: name -> lang -> value
}

// NewTranslator creates a new translator
func NewTranslator(dbPool db.Querier) *Translator {
	return &Translator{
		dbPool: dbPool,
		cache:  make(map[string]map[string]string),
	}
}

// TranslationKey represents a translation key
type TranslationKey struct {
	Name  string // Format: "model,field" or "model,field,record_id"
	ResID *int   // Optional resource ID for record-specific translations
}

// getCandidateLanguages returns a list of language codes to try in fallback order
func getCandidateLanguages(lang string) []string {
	if lang == "" {
		return []string{"en_US"}
	}

	candidates := []string{lang}

	// Base language fallback (e.g. "fr_FR" -> "fr")
	if strings.Contains(lang, "_") {
		parts := strings.Split(lang, "_")
		if parts[0] != "" && parts[0] != lang {
			candidates = append(candidates, parts[0])
		}
	} else {
		// If language code only (e.g. "fr"), try default locale for that language (e.g. "fr_FR")
		for code, loc := range DefaultLocales {
			if loc.Language == lang && code != lang {
				candidates = append(candidates, code)
				break
			}
		}
	}

	// Default language fallback
	if lang != "en_US" && lang != "en" {
		candidates = append(candidates, "en_US")
	}

	return candidates
}

// GetTranslation retrieves a translation for a given key and language with fallback support
func (t *Translator) GetTranslation(ctx context.Context, key TranslationKey, lang string, fallback string) (string, error) {
	if lang == "" {
		lang = "en_US" // Default language
	}

	candidates := getCandidateLanguages(lang)

	// Step 1: Check cache across candidate languages
	for _, candLang := range candidates {
		// Check exact cache key (with res_id if present)
		cacheKey := t.buildCacheKey(key.Name, key.ResID)
		if langMap, exists := t.cache[cacheKey]; exists {
			if value, exists := langMap[candLang]; exists && value != "" {
				return value, nil
			}
		}

		// If res_id is present, check model-level cache fallback
		if key.ResID != nil {
			if langMap, exists := t.cache[key.Name]; exists {
				if value, exists := langMap[candLang]; exists && value != "" {
					return value, nil
				}
			}
		}
	}

	if t.dbPool == nil {
		return fallback, nil
	}

	// Step 2: Query database across candidate languages
	for _, candLang := range candidates {
		// If res_id is present, try record-level translation first
		if key.ResID != nil {
			var value sql.NullString
			query := `
				SELECT value
				FROM ir_translation
				WHERE name = $1 AND lang = $2 AND res_id = $3
				ORDER BY id DESC LIMIT 1
			`
			err := t.dbPool.QueryRow(ctx, query, key.Name, candLang, *key.ResID).Scan(&value)
			if err == nil && value.Valid && value.String != "" {
				translated := value.String
				cacheKey := t.buildCacheKey(key.Name, key.ResID)
				t.updateCache(cacheKey, candLang, translated)
				return translated, nil
			}
		}

		// Try model-level translation (res_id IS NULL)
		var value sql.NullString
		query := `
			SELECT value
			FROM ir_translation
			WHERE name = $1 AND lang = $2 AND res_id IS NULL
			ORDER BY id DESC LIMIT 1
		`
		err := t.dbPool.QueryRow(ctx, query, key.Name, candLang).Scan(&value)
		if err == nil && value.Valid && value.String != "" {
			translated := value.String
			t.updateCache(key.Name, candLang, translated)
			if key.ResID != nil {
				cacheKey := t.buildCacheKey(key.Name, key.ResID)
				t.updateCache(cacheKey, candLang, translated)
			}
			return translated, nil
		}
	}

	return fallback, nil
}

// GetTranslationsBatch retrieves translations for multiple keys in a single query with fallback support.
// Returns a map from cache key to translated value.
func (t *Translator) GetTranslationsBatch(ctx context.Context, keys []TranslationKey, lang string) (map[string]string, error) {
	if len(keys) == 0 {
		return map[string]string{}, nil
	}
	if lang == "" {
		lang = "en_US"
	}

	results := make(map[string]string, len(keys))
	candidates := getCandidateLanguages(lang)

	// Step 1: Check cache across candidate languages
	for _, key := range keys {
		cacheKey := t.buildCacheKey(key.Name, key.ResID)
		for _, candLang := range candidates {
			if langMap, exists := t.cache[cacheKey]; exists {
				if value, exists := langMap[candLang]; exists && value != "" {
					results[cacheKey] = value
					break
				}
			}
			if key.ResID != nil {
				if langMap, exists := t.cache[key.Name]; exists {
					if value, exists := langMap[candLang]; exists && value != "" {
						results[cacheKey] = value
						break
					}
				}
			}
		}
	}

	if t.dbPool == nil {
		return results, nil
	}

	// Step 2: Query database across candidate languages for missing translations
	for _, candLang := range candidates {
		var uncachedResIDs []interface{} // pairs of (name, res_id)

		for _, key := range keys {
			cacheKey := t.buildCacheKey(key.Name, key.ResID)
			if _, exists := results[cacheKey]; exists {
				continue
			}
			if key.ResID != nil {
				uncachedResIDs = append(uncachedResIDs, key.Name, *key.ResID)
			}
		}

		// Batch query for keys with res_id
		if len(uncachedResIDs) > 0 {
			conditions := make([]string, 0, len(uncachedResIDs)/2)
			args := []interface{}{candLang}
			argIdx := 2
			for i := 0; i < len(uncachedResIDs); i += 2 {
				conditions = append(conditions, fmt.Sprintf("(name = $%d AND res_id = $%d)", argIdx, argIdx+1))
				args = append(args, uncachedResIDs[i], uncachedResIDs[i+1])
				argIdx += 2
			}

			query := fmt.Sprintf(`
				SELECT name, res_id, value
				FROM ir_translation
				WHERE lang = $1 AND state = 'translated' AND (%s)
			`, joinStrings(conditions, " OR "))

			rows, err := t.dbPool.Query(ctx, query, args...)
			if err == nil {
				for rows.Next() {
					var name, value string
					var resID int
					if err := rows.Scan(&name, &resID, &value); err != nil {
						continue
					}
					cacheKey := fmt.Sprintf("%s:%d", name, resID)
					results[cacheKey] = value
					t.updateCache(cacheKey, candLang, value)
				}
				rows.Close()
			}
		}

		// Batch query for model-level keys and fallback for missing res_id keys
		var modelNames []string
		modelNameSet := make(map[string]bool)
		for _, key := range keys {
			cacheKey := t.buildCacheKey(key.Name, key.ResID)
			if _, exists := results[cacheKey]; exists {
				continue
			}
			if !modelNameSet[key.Name] {
				modelNames = append(modelNames, key.Name)
				modelNameSet[key.Name] = true
			}
		}

		if len(modelNames) > 0 {
			args := []interface{}{candLang}
			placeholders := make([]string, len(modelNames))
			for i, name := range modelNames {
				args = append(args, name)
				placeholders[i] = fmt.Sprintf("$%d", i+2)
			}

			query := fmt.Sprintf(`
				SELECT name, value
				FROM ir_translation
				WHERE lang = $1 AND state = 'translated' AND res_id IS NULL AND name IN (%s)
			`, joinStrings(placeholders, ", "))

			rows, err := t.dbPool.Query(ctx, query, args...)
			if err == nil {
				for rows.Next() {
					var name, value string
					if err := rows.Scan(&name, &value); err != nil {
						continue
					}
					t.updateCache(name, candLang, value)
					for _, key := range keys {
						if key.Name == name {
							cacheKey := t.buildCacheKey(key.Name, key.ResID)
							if _, exists := results[cacheKey]; !exists {
								results[cacheKey] = value
							}
						}
					}
				}
				rows.Close()
			}
		}
	}

	return results, nil
}

// joinStrings joins strings with a separator (avoids importing strings package)
func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	result := strs[0]
	for _, s := range strs[1:] {
		result += sep + s
	}
	return result
}

// Translate translates a field value
func (t *Translator) Translate(ctx context.Context, model string, field string, value string, lang string, resID *int) (string, error) {
	if lang == "" || lang == "en_US" {
		return value, nil // No translation needed for default language
	}

	key := TranslationKey{
		Name:  fmt.Sprintf("%s,%s", model, field),
		ResID: resID,
	}

	return t.GetTranslation(ctx, key, lang, value)
}

// SetTranslation sets a translation
func (t *Translator) SetTranslation(ctx context.Context, key TranslationKey, lang string, value string) error {
	if lang == "" {
		lang = "en_US"
	}

	// Update cache
	cacheKey := t.buildCacheKey(key.Name, key.ResID)
	t.updateCache(cacheKey, lang, value)

	if t.dbPool == nil {
		return nil
	}

	query := `
		INSERT INTO ir_translation (name, res_id, lang, value, state)
		VALUES ($1, $2, $3, $4, 'translated')
		ON CONFLICT (name, res_id, lang) 
		DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP, state = 'translated'
	`

	_, err := t.dbPool.Exec(ctx, query, key.Name, key.ResID, lang, value)
	return err
}

// LoadTranslations loads all translations for a given language
func (t *Translator) LoadTranslations(ctx context.Context, lang string) error {
	if lang == "" {
		lang = "en_US"
	}

	if t.dbPool == nil {
		return nil
	}

	query := `
		SELECT name, COALESCE(res_id::text, ''), value
		FROM ir_translation
		WHERE lang = $1 AND state = 'translated'
	`

	rows, err := t.dbPool.Query(ctx, query, lang)
	if err != nil {
		return fmt.Errorf("failed to load translations: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var name, resIDStr, value string
		if err := rows.Scan(&name, &resIDStr, &value); err != nil {
			continue
		}

		var resID *int
		if resIDStr != "" {
			var id int
			if _, err := fmt.Sscanf(resIDStr, "%d", &id); err == nil {
				resID = &id
			}
		}

		cacheKey := t.buildCacheKey(name, resID)
		t.updateCache(cacheKey, lang, value)
	}

	return rows.Err()
}

// ClearCache clears the translation cache
func (t *Translator) ClearCache() {
	t.cache = make(map[string]map[string]string)
}

// buildCacheKey builds a cache key from name and optional res_id
func (t *Translator) buildCacheKey(name string, resID *int) string {
	if resID != nil {
		return fmt.Sprintf("%s:%d", name, *resID)
	}
	return name
}

// updateCache updates the translation cache
func (t *Translator) updateCache(cacheKey, lang, value string) {
	if t.cache[cacheKey] == nil {
		t.cache[cacheKey] = make(map[string]string)
	}
	t.cache[cacheKey][lang] = value
}

// GetAvailableLanguages returns list of available languages
func (t *Translator) GetAvailableLanguages(ctx context.Context) ([]string, error) {
	if t.dbPool == nil {
		return []string{"en_US"}, nil
	}

	query := `
		SELECT DISTINCT lang
		FROM ir_translation
		ORDER BY lang
	`

	rows, err := t.dbPool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get languages: %w", err)
	}
	defer rows.Close()

	var languages []string
	for rows.Next() {
		var lang string
		if err := rows.Scan(&lang); err != nil {
			continue
		}
		languages = append(languages, lang)
	}

	return languages, rows.Err()
}
