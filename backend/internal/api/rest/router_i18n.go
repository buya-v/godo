package rest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/i18n"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"
)

// Translation authorization (security-and-base G1).
//
// ir_translation holds two kinds of rows. Term translations (res_id NULL) are
// labels and UI strings keyed "model,field"; they carry no record data and are
// served to every caller, anonymous included, so the login page can switch
// language. Record translations (res_id set) are translated field values of a
// record and are record data: they are returned only for records the caller
// can read through the ORM (operations.Search: ACL, record rules and the
// Organisation scope). Changing a record translation needs write access on
// the translated model and a readable record; changing a term translation
// needs a superuser, because it is the fallback value for every record. Every route except the public bundle, languages and
// locales needs an authenticated uid.

// requireTranslationUser returns the caller's uid, or writes 401 and returns
// false when the caller is anonymous.
func (r *Router) requireTranslationUser(c *gin.Context) (int64, bool) {
	userID, ok := security.GetUserID(c.Request.Context())
	if !ok || userID <= 0 {
		r.respondWithError(c, http.StatusUnauthorized, fmt.Errorf("authentication required"))
		return 0, false
	}
	return userID, true
}

// translationModel returns the model a translation name ("model,field")
// belongs to.
func translationModel(name string) string {
	model, _, _ := strings.Cut(name, ",")
	return strings.TrimSpace(model)
}

// readableRecordIDs returns the subset of ids the caller can read on model
// through the ORM search path, which applies the caller's record rules and
// Organisation scope from the request environment. Archived records stay
// visible: their translations are still the caller's to see.
func (r *Router) readableRecordIDs(ctx context.Context, model string, ids []int64) ([]int64, error) {
	modelDef, ok := r.registry.Get(model)
	if !ok {
		return nil, nil
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if envObj, hasEnv := env.FromContext(ctx); hasEnv {
		ctx = env.WithEnv(ctx, envObj.WithContext("active_test", false))
	}
	inValues := make([]interface{}, len(ids))
	for i, id := range ids {
		inValues[i] = id
	}
	return operations.Search(ctx, r.dbPool, model, modelDef.Table(),
		dom.Domain{[]interface{}{"id", "in", inValues}}, 0, 0, "")
}

// authorizeTranslationWrite decides whether the caller may create, change or
// delete the translation called name for record resID (nil: a term
// translation, administrator only). It writes the error response and returns false on denial.
func (r *Router) authorizeTranslationWrite(c *gin.Context, name string, resID *int) bool {
	ctx := c.Request.Context()
	if security.IsSuperuser(ctx) {
		return true
	}
	if resID == nil {
		// A term translation is the fallback value of the field for every
		// record of the model in every Organisation, and the public bundle
		// serves it: write access on the model is not enough. No ACL on
		// ir.model is seeded, so the superuser is the one administrator
		// capability that can be checked reliably.
		r.respondWithError(c, http.StatusForbidden, fmt.Errorf("access denied: term translations can only be changed by an administrator"))
		return false
	}
	model := translationModel(name)
	if model == "" || !r.registry.Exists(model) {
		// Not a model translation (a free UI string or an unknown model):
		// nothing to check access against, so only a superuser may change it.
		r.respondWithError(c, http.StatusForbidden, fmt.Errorf("access denied: translation %q is not a translation of a known model", name))
		return false
	}
	if !r.checkPermission(ctx, c, model, security.PermWrite) {
		return false
	}
	if *resID <= 0 {
		r.respondWithError(c, http.StatusBadRequest, NewValidationError("res_id", "res_id must be a positive record id"))
		return false
	}
	readable, err := r.readableRecordIDs(ctx, model, []int64{int64(*resID)})
	if err != nil {
		log.Error().Err(err).Str("model", model).Int("res_id", *resID).Msg("translation write: record access check failed")
		r.respondWithError(c, http.StatusInternalServerError, fmt.Errorf("failed to check record access"))
		return false
	}
	if len(readable) != 1 {
		r.respondWithError(c, http.StatusForbidden, fmt.Errorf("access denied: record %d of %s is not accessible", *resID, model))
		return false
	}
	return true
}

// recordTranslationScope returns an SQL predicate over ir_translation that
// keeps every term translation and only the record translations whose record
// the caller can read, plus the arguments extended for it. base/baseArgs is
// the caller's own filter, used to bound the candidate records. It fails
// closed: an anonymous caller, a request without a security service, an
// unknown model or a model without read access keeps no record translation,
// and a lookup error is returned rather than skipped.
func (r *Router) recordTranslationScope(ctx context.Context, base string, baseArgs []interface{}) (string, []interface{}, error) {
	args := append([]interface{}{}, baseArgs...)
	if security.IsSuperuser(ctx) {
		return "TRUE", args, nil
	}
	userID, _ := security.GetUserID(ctx)
	service, hasService := security.FromContext(ctx)
	if userID <= 0 || !hasService || service == nil {
		return "res_id IS NULL", args, nil
	}

	query := `SELECT DISTINCT split_part(name, ',', 1), res_id FROM ir_translation WHERE res_id IS NOT NULL`
	if base != "" {
		query += ` AND ` + base
	}
	rows, err := r.dbPool.Query(ctx, query, baseArgs...)
	if err != nil {
		return "", nil, fmt.Errorf("list translated records: %w", err)
	}
	candidates := make(map[string][]int64)
	for rows.Next() {
		var model string
		var resID int64
		if err := rows.Scan(&model, &resID); err != nil {
			rows.Close()
			return "", nil, fmt.Errorf("scan translated record: %w", err)
		}
		candidates[model] = append(candidates[model], resID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", nil, fmt.Errorf("list translated records: %w", err)
	}

	models := make([]string, 0, len(candidates))
	for model := range candidates {
		models = append(models, model)
	}
	sort.Strings(models)

	clauses := []string{"res_id IS NULL"}
	for _, model := range models {
		if !r.registry.Exists(model) {
			continue
		}
		allowed, err := service.CheckAccess(ctx, model, security.PermRead, userID)
		if err != nil {
			return "", nil, fmt.Errorf("check read access on %s: %w", model, err)
		}
		if !allowed {
			continue
		}
		readable, err := r.readableRecordIDs(ctx, model, candidates[model])
		if err != nil {
			return "", nil, fmt.Errorf("resolve readable %s records: %w", model, err)
		}
		if len(readable) == 0 {
			continue
		}
		args = append(args, model, readable)
		clauses = append(clauses, fmt.Sprintf("(split_part(name, ',', 1) = $%d AND res_id = ANY($%d::bigint[]))", len(args)-1, len(args)))
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args, nil
}

// GetTranslations returns translations for a given language
func (r *Router) GetTranslations(c *gin.Context) {
	lang := c.Param("lang")
	if lang == "" {
		lang = "en_US" // Default language
	}

	ctx := c.Request.Context()

	// Term translations for everyone; record translations only for records
	// the caller can read (none for an anonymous caller).
	base := `lang = $1 AND state = 'translated'`
	scope, args, err := r.recordTranslationScope(ctx, base, []interface{}{lang})
	if err != nil {
		log.Error().Err(err).Str("lang", lang).Msg("translation bundle: record access check failed")
		r.respondWithError(c, 500, fmt.Errorf("failed to check record access"))
		return
	}
	query := `
		SELECT name, COALESCE(res_id::text, ''), value
		FROM ir_translation
		WHERE ` + base + ` AND ` + scope + `
		ORDER BY name, res_id NULLS FIRST
	`

	rows, err := r.dbPool.Query(ctx, query, args...)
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
	if _, ok := r.requireTranslationUser(c); !ok {
		return
	}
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

	if !r.authorizeTranslationWrite(c, req.Name, req.ResID) {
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
	if _, ok := r.requireTranslationUser(c); !ok {
		return
	}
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

	// Build the filter once; the list and its count share it.
	where := `1=1`
	args := []interface{}{}

	if lang != "" {
		args = append(args, lang)
		where += ` AND lang = $` + itoa(len(args))
	}

	if search != "" {
		args = append(args, "%"+search+"%")
		n := itoa(len(args))
		where += ` AND (name ILIKE $` + n + ` OR value ILIKE $` + n + ` OR src ILIKE $` + n + `)`
	}

	// Restrict record translations to records the caller can read, in SQL so
	// that the total and the pagination only ever count visible rows.
	scope, scopedArgs, err := r.recordTranslationScope(ctx, where, args)
	if err != nil {
		log.Error().Err(err).Msg("translation list: record access check failed")
		r.respondWithError(c, 500, fmt.Errorf("failed to check record access"))
		return
	}
	args = scopedArgs
	argCount := len(args)
	where += ` AND ` + scope

	query := `
		SELECT id, name, COALESCE(res_id, 0), lang, COALESCE(src, ''), value, state, create_date, write_date
		FROM ir_translation
		WHERE ` + where
	countQuery := `SELECT COUNT(*) FROM ir_translation WHERE ` + where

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
	if _, ok := r.requireTranslationUser(c); !ok {
		return
	}
	ctx := c.Request.Context()

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		r.respondWithError(c, 400, NewValidationError("id", "Translation ID is required"))
		return
	}

	// Authorize against the model (and record) the translation belongs to.
	var name string
	var resID *int
	if err := r.dbPool.QueryRow(ctx, `SELECT name, res_id FROM ir_translation WHERE id = $1`, id).Scan(&name, &resID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			r.respondWithError(c, 404, NewNotFoundError("Translation"))
			return
		}
		r.respondWithError(c, 500, err)
		return
	}
	if !r.authorizeTranslationWrite(c, name, resID) {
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

// SetupI18nRoutes sets up i18n-related routes. Public (the login page needs
// them): the language bundle, which carries record translations only for
// records the caller can read, so none when anonymous; the language list; the
// locale list. Every other route needs an authenticated uid.
func (r *Router) SetupI18nRoutes() {
	api := r.engine.Group("/api/v1")
	{
		api.GET("/i18n/:lang", r.GetTranslations)                // public; record rows filtered
		api.POST("/i18n/translation", r.SetTranslation)          // auth + write on model
		api.GET("/i18n/languages", r.GetAvailableLanguages)      // public; language codes only
		api.GET("/i18n/locales", r.GetSupportedLocales)          // public; static locale table
		api.GET("/i18n/translations", r.ListTranslations)        // auth; record rows filtered
		api.DELETE("/i18n/translation/:id", r.DeleteTranslation) // auth + write on model
	}
}
