package rest

import (
	"fmt"

	"github.com/buya-v/godo/internal/i18n"

	"github.com/gin-gonic/gin"
)

// GetTranslations returns translations for a given language
func (r *Router) GetTranslations(c *gin.Context) {
	lang := c.Param("lang")
	if lang == "" {
		lang = "en_US" // Default language
	}

	ctx := c.Request.Context()
	translator := i18n.NewTranslator(r.dbPool)

	// Load translations for the requested language
	if err := translator.LoadTranslations(ctx, lang); err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Get all translations for the language
	query := `
		SELECT name, COALESCE(res_id::text, ''), value
		FROM ir_translation
		WHERE lang = $1 AND state = 'translated'
		ORDER BY name, res_id NULLS FIRST
	`

	rows, err := r.dbPool.Query(ctx, query, lang)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}
	defer rows.Close()

	translations := make(map[string]string)
	recordTranslations := make(map[string]map[string]string) // record_key -> field -> value

	for rows.Next() {
		var name, resIDStr, value string
		if err := rows.Scan(&name, &resIDStr, &value); err != nil {
			continue
		}

		if resIDStr == "" {
			// Model-level translation
			translations[name] = value
		} else {
			// Record-specific translation
			if recordTranslations[name] == nil {
				recordTranslations[name] = make(map[string]string)
			}
			recordTranslations[name][resIDStr] = value
		}
	}

	// Get locale information
	locale := i18n.GetLocale(lang)

	c.JSON(200, gin.H{
		"lang":               lang,
		"translations":       translations,
		"recordTranslations": recordTranslations,
		"locale": gin.H{
			"code":           locale.Code,
			"language":       locale.Language,
			"country":        locale.Country,
			"dateFormat":     locale.DateFormat,
			"timeFormat":     locale.TimeFormat,
			"dateTimeFormat": locale.DateTimeFormat,
			"decimalPoint":   locale.DecimalPoint,
			"thousandsSep":   locale.ThousandsSep,
			"currency":       locale.Currency,
		},
	})
}

// SetTranslation sets a translation
func (r *Router) SetTranslation(c *gin.Context) {
	ctx := c.Request.Context()
	translator := i18n.NewTranslator(r.dbPool)

	var req struct {
		Name  string `json:"name" binding:"required"`
		ResID *int   `json:"res_id"`
		Lang  string `json:"lang" binding:"required"`
		Value string `json:"value" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		r.respondWithError(c, 400, err)
		return
	}

	key := i18n.TranslationKey{
		Name:  req.Name,
		ResID: req.ResID,
	}

	if err := translator.SetTranslation(ctx, key, req.Lang, req.Value); err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"message": "Translation set successfully",
	})
}

// GetAvailableLanguages returns list of available languages
func (r *Router) GetAvailableLanguages(c *gin.Context) {
	ctx := c.Request.Context()
	translator := i18n.NewTranslator(r.dbPool)

	languages, err := translator.GetAvailableLanguages(ctx)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"languages": languages,
	})
}

// GetSupportedLocales returns all supported locale configurations
func (r *Router) GetSupportedLocales(c *gin.Context) {
	locales := i18n.GetSupportedLocales()

	result := make([]gin.H, 0, len(locales))
	for _, locale := range locales {
		result = append(result, gin.H{
			"code":           locale.Code,
			"language":       locale.Language,
			"country":        locale.Country,
			"dateFormat":     locale.DateFormat,
			"timeFormat":     locale.TimeFormat,
			"dateTimeFormat": locale.DateTimeFormat,
			"decimalPoint":   locale.DecimalPoint,
			"thousandsSep":   locale.ThousandsSep,
			"currency":       locale.Currency,
		})
	}

	c.JSON(200, gin.H{
		"locales": result,
	})
}

// ListTranslations returns all translations with pagination and filtering
func (r *Router) ListTranslations(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse query parameters
	lang := c.Query("lang")
	search := c.Query("search")
	limit := 50
	offset := 0

	if l := c.Query("limit"); l != "" {
		if n, err := parseInt(l); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	if o := c.Query("offset"); o != "" {
		if n, err := parseInt(o); err == nil && n >= 0 {
			offset = n
		}
	}

	// Build query
	query := `
		SELECT id, name, COALESCE(res_id, 0), lang, COALESCE(src, ''), value, state, create_date, write_date
		FROM ir_translation
		WHERE 1=1
	`
	countQuery := `SELECT COUNT(*) FROM ir_translation WHERE 1=1`
	args := []interface{}{}
	argCount := 0

	if lang != "" {
		argCount++
		query += ` AND lang = $` + itoa(argCount)
		countQuery += ` AND lang = $` + itoa(argCount)
		args = append(args, lang)
	}

	if search != "" {
		argCount++
		searchPattern := "%" + search + "%"
		query += ` AND (name ILIKE $` + itoa(argCount) + ` OR value ILIKE $` + itoa(argCount) + ` OR src ILIKE $` + itoa(argCount) + `)`
		countQuery += ` AND (name ILIKE $` + itoa(argCount) + ` OR value ILIKE $` + itoa(argCount) + ` OR src ILIKE $` + itoa(argCount) + `)`
		args = append(args, searchPattern)
	}

	query += ` ORDER BY name, lang, res_id NULLS FIRST`
	query += ` LIMIT $` + itoa(argCount+1) + ` OFFSET $` + itoa(argCount+2)

	// Get total count
	var total int
	if err := r.dbPool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Get translations
	queryArgs := append(args, limit, offset)
	rows, err := r.dbPool.Query(ctx, query, queryArgs...)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}
	defer rows.Close()

	translations := make([]gin.H, 0)
	for rows.Next() {
		var id int64
		var name string
		var resID int
		var lang, src, value, state string
		var createdAt, updatedAt interface{}

		if err := rows.Scan(&id, &name, &resID, &lang, &src, &value, &state, &createdAt, &updatedAt); err != nil {
			continue
		}

		item := gin.H{
			"id":          id,
			"name":        name,
			"lang":        lang,
			"src":         src,
			"value":       value,
			"state":       state,
			"create_date": createdAt,
			"write_date":  updatedAt,
		}
		if resID > 0 {
			item["res_id"] = resID
		}
		translations = append(translations, item)
	}

	c.JSON(200, gin.H{
		"translations": translations,
		"total":        total,
		"limit":        limit,
		"offset":       offset,
	})
}

// DeleteTranslation deletes a translation by ID
func (r *Router) DeleteTranslation(c *gin.Context) {
	ctx := c.Request.Context()

	id := c.Param("id")
	if id == "" {
		r.respondWithError(c, 400, NewValidationError("id", "Translation ID is required"))
		return
	}

	result, err := r.dbPool.Exec(ctx, `DELETE FROM ir_translation WHERE id = $1`, id)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	if result.RowsAffected() == 0 {
		r.respondWithError(c, 404, NewNotFoundError("Translation"))
		return
	}

	c.JSON(200, gin.H{
		"message": "Translation deleted successfully",
	})
}

// helper function to convert int to string
func itoa(i int) string {
	return fmt.Sprintf("%d", i)
}

// helper function to parse int from string
func parseInt(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

// SetupI18nRoutes sets up i18n-related routes
func (r *Router) SetupI18nRoutes() {
	api := r.engine.Group("/api/v1")
	{
		api.GET("/i18n/:lang", r.GetTranslations)
		api.POST("/i18n/translation", r.SetTranslation)
		api.GET("/i18n/languages", r.GetAvailableLanguages)
		api.GET("/i18n/locales", r.GetSupportedLocales)
		api.GET("/i18n/translations", r.ListTranslations)
		api.DELETE("/i18n/translation/:id", r.DeleteTranslation)
	}
}
