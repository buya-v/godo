package i18n

import (
	"context"
	"database/sql"
	"fmt"

	"godo/internal/db"
)

// Translator provides internationalization functionality
type Translator struct {
	dbPool *db.Pool
	cache  map[string]map[string]string // Cache: name -> lang -> value
}

// NewTranslator creates a new translator
func NewTranslator(dbPool *db.Pool) *Translator {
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

// GetTranslation retrieves a translation for a given key and language
func (t *Translator) GetTranslation(ctx context.Context, key TranslationKey, lang string, fallback string) (string, error) {
	if lang == "" {
		lang = "en_US" // Default language
	}

	// Check cache first
	cacheKey := t.buildCacheKey(key.Name, key.ResID)
	if langMap, exists := t.cache[cacheKey]; exists {
		if value, exists := langMap[lang]; exists {
			return value, nil
		}
	}

	// Query database
	var value sql.NullString
	query := `
		SELECT value
		FROM ir_translation
		WHERE name = $1 AND lang = $2
	`
	args := []interface{}{key.Name, lang}

	if key.ResID != nil {
		query += ` AND res_id = $3`
		args = append(args, *key.ResID)
	} else {
		query += ` AND res_id IS NULL`
	}

	query += ` ORDER BY res_id NULLS LAST LIMIT 1`

	err := t.dbPool.QueryRow(ctx, query, args...).Scan(&value)

	if err == nil && value.Valid {
		translated := value.String
		// Update cache
		t.updateCache(cacheKey, lang, translated)
		return translated, nil
	}

	// No translation found, log for tracking and return fallback
	if err != sql.ErrNoRows {
		// Log actual errors (not just missing translations)
		// In production, use proper logging
		_ = err
	}
	// Note: Missing translation - could log to metrics/monitoring here
	return fallback, nil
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

	query := `
		INSERT INTO ir_translation (name, res_id, lang, value, state)
		VALUES ($1, $2, $3, $4, 'translated')
		ON CONFLICT (name, res_id, lang) 
		DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP, state = 'translated'
	`

	_, err := t.dbPool.Exec(ctx, query, key.Name, key.ResID, lang, value)
	if err == nil {
		// Update cache
		cacheKey := t.buildCacheKey(key.Name, key.ResID)
		t.updateCache(cacheKey, lang, value)
	}

	return err
}

// LoadTranslations loads all translations for a given language
func (t *Translator) LoadTranslations(ctx context.Context, lang string) error {
	if lang == "" {
		lang = "en_US"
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

		cacheKey := t.buildCacheKey(name, nil)
		if resIDStr != "" {
			// For now, we'll cache without res_id distinction
			// In production, we'd want a more sophisticated cache key
		}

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
