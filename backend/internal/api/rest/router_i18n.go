package rest

import (
	"godo/internal/i18n"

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
		"lang":              lang,
		"translations":      translations,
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
		Name   string `json:"name" binding:"required"`
		ResID  *int   `json:"res_id"`
		Lang   string `json:"lang" binding:"required"`
		Value  string `json:"value" binding:"required"`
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

// SetupI18nRoutes sets up i18n-related routes
func (r *Router) SetupI18nRoutes() {
	api := r.engine.Group("/api/v1")
	{
		api.GET("/i18n/:lang", r.GetTranslations)
		api.POST("/i18n/translation", r.SetTranslation)
		api.GET("/i18n/languages", r.GetAvailableLanguages)
	}
}

