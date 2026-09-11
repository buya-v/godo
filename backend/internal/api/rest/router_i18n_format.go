package rest

import (
	"strconv"
	"time"

	"github.com/buya-v/godo/internal/i18n"

	"github.com/gin-gonic/gin"
)

// FormatDate formats a date according to locale
func (r *Router) FormatDate(c *gin.Context) {
	lang := c.Query("lang")
	if lang == "" {
		lang = "en_US"
	}

	dateStr := c.Query("date")
	if dateStr == "" {
		r.respondWithError(c, 400, gin.Error{Err: gin.Error{Err: nil}, Meta: "date parameter required"})
		return
	}

	// Parse date (expecting ISO format or timestamp)
	var t time.Time

	// Try timestamp first
	if timestamp, err := strconv.ParseInt(dateStr, 10, 64); err == nil {
		t = time.Unix(timestamp, 0)
	} else {
		// Try ISO format
		if parsedTime, err := time.Parse(time.RFC3339, dateStr); err == nil {
			t = parsedTime
		} else {
			// Try simple date format
			if parsedTime, err := time.Parse("2006-01-02", dateStr); err == nil {
				t = parsedTime
			} else {
				r.respondWithError(c, 400, err)
				return
			}
		}
	}

	locale := i18n.GetLocale(lang)
	formatted := i18n.FormatDate(t, locale)

	c.JSON(200, gin.H{
		"date":      dateStr,
		"formatted": formatted,
		"locale":    lang,
	})
}

// FormatTime formats a time according to locale
func (r *Router) FormatTime(c *gin.Context) {
	lang := c.Query("lang")
	if lang == "" {
		lang = "en_US"
	}

	timeStr := c.Query("time")
	if timeStr == "" {
		r.respondWithError(c, 400, gin.Error{Err: gin.Error{Err: nil}, Meta: "time parameter required"})
		return
	}

	// Parse time (expecting ISO format or timestamp)
	var t time.Time

	if timestamp, err := strconv.ParseInt(timeStr, 10, 64); err == nil {
		t = time.Unix(timestamp, 0)
	} else {
		if parsedTime, err := time.Parse(time.RFC3339, timeStr); err == nil {
			t = parsedTime
		} else {
			r.respondWithError(c, 400, err)
			return
		}
	}

	locale := i18n.GetLocale(lang)
	formatted := i18n.FormatTime(t, locale)

	c.JSON(200, gin.H{
		"time":      timeStr,
		"formatted": formatted,
		"locale":    lang,
	})
}

// FormatDateTime formats a date and time according to locale
func (r *Router) FormatDateTime(c *gin.Context) {
	lang := c.Query("lang")
	if lang == "" {
		lang = "en_US"
	}

	dateTimeStr := c.Query("datetime")
	if dateTimeStr == "" {
		r.respondWithError(c, 400, gin.Error{Err: gin.Error{Err: nil}, Meta: "datetime parameter required"})
		return
	}

	// Parse datetime
	var t time.Time

	if timestamp, err := strconv.ParseInt(dateTimeStr, 10, 64); err == nil {
		t = time.Unix(timestamp, 0)
	} else {
		if parsedTime, err := time.Parse(time.RFC3339, dateTimeStr); err == nil {
			t = parsedTime
		} else {
			r.respondWithError(c, 400, err)
			return
		}
	}

	locale := i18n.GetLocale(lang)
	formatted := i18n.FormatDateTime(t, locale)

	c.JSON(200, gin.H{
		"datetime":  dateTimeStr,
		"formatted": formatted,
		"locale":    lang,
	})
}

// FormatNumber formats a number according to locale
func (r *Router) FormatNumber(c *gin.Context) {
	lang := c.Query("lang")
	if lang == "" {
		lang = "en_US"
	}

	numberStr := c.Query("number")
	if numberStr == "" {
		r.respondWithError(c, 400, gin.Error{Err: gin.Error{Err: nil}, Meta: "number parameter required"})
		return
	}

	number, err := strconv.ParseFloat(numberStr, 64)
	if err != nil {
		r.respondWithError(c, 400, err)
		return
	}

	decimals := 2
	if decimalsStr := c.Query("decimals"); decimalsStr != "" {
		if d, err := strconv.Atoi(decimalsStr); err == nil {
			decimals = d
		}
	}

	locale := i18n.GetLocale(lang)
	formatted := i18n.FormatNumber(number, decimals, locale)

	c.JSON(200, gin.H{
		"number":    numberStr,
		"formatted": formatted,
		"locale":    lang,
	})
}

// FormatCurrency formats a currency amount according to locale
func (r *Router) FormatCurrency(c *gin.Context) {
	lang := c.Query("lang")
	if lang == "" {
		lang = "en_US"
	}

	amountStr := c.Query("amount")
	if amountStr == "" {
		r.respondWithError(c, 400, gin.Error{Err: gin.Error{Err: nil}, Meta: "amount parameter required"})
		return
	}

	amount, err := strconv.ParseFloat(amountStr, 64)
	if err != nil {
		r.respondWithError(c, 400, err)
		return
	}

	locale := i18n.GetLocale(lang)
	formatted := i18n.FormatCurrency(amount, locale)

	c.JSON(200, gin.H{
		"amount":    amountStr,
		"formatted": formatted,
		"locale":    lang,
		"currency":  locale.Currency,
	})
}

// GetLocale returns locale information for a language
func (r *Router) GetLocale(c *gin.Context) {
	lang := c.Param("lang")
	if lang == "" {
		lang = "en_US"
	}

	locale := i18n.GetLocale(lang)

	c.JSON(200, gin.H{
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

// SetupI18nFormatRoutes sets up i18n formatting routes
func (r *Router) SetupI18nFormatRoutes() {
	api := r.engine.Group("/api/v1/i18n")
	{
		api.GET("/format/date", r.FormatDate)
		api.GET("/format/time", r.FormatTime)
		api.GET("/format/datetime", r.FormatDateTime)
		api.GET("/format/number", r.FormatNumber)
		api.GET("/format/currency", r.FormatCurrency)
		api.GET("/locale/:lang", r.GetLocale)
	}
}
