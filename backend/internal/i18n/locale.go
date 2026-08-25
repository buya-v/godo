package i18n

import (
	"fmt"
	"strings"
	"time"
)

// Locale represents locale information
type Locale struct {
	Code           string // e.g., "en_US", "fr_FR"
	Language       string // e.g., "en", "fr"
	Country        string // e.g., "US", "FR"
	DateFormat     string // e.g., "MM/DD/YYYY", "DD/MM/YYYY"
	TimeFormat     string // e.g., "HH:mm", "hh:mm A"
	DateTimeFormat string // Combined format
	DecimalPoint   string // "." or ","
	ThousandsSep   string // "," or "."
	Currency       string // Currency code
}

// DefaultLocales contains default locale configurations
var DefaultLocales = map[string]*Locale{
	"en_US": {
		Code:           "en_US",
		Language:       "en",
		Country:        "US",
		DateFormat:     "MM/DD/YYYY",
		TimeFormat:     "hh:mm A",
		DateTimeFormat: "MM/DD/YYYY hh:mm A",
		DecimalPoint:   ".",
		ThousandsSep:   ",",
		Currency:       "USD",
	},
	"en_GB": {
		Code:           "en_GB",
		Language:       "en",
		Country:        "GB",
		DateFormat:     "DD/MM/YYYY",
		TimeFormat:     "HH:mm",
		DateTimeFormat: "DD/MM/YYYY HH:mm",
		DecimalPoint:   ".",
		ThousandsSep:   ",",
		Currency:       "GBP",
	},
	"fr_FR": {
		Code:           "fr_FR",
		Language:       "fr",
		Country:        "FR",
		DateFormat:     "DD/MM/YYYY",
		TimeFormat:     "HH:mm",
		DateTimeFormat: "DD/MM/YYYY HH:mm",
		DecimalPoint:   ",",
		ThousandsSep:   " ",
		Currency:       "EUR",
	},
	"de_DE": {
		Code:           "de_DE",
		Language:       "de",
		Country:        "DE",
		DateFormat:     "DD.MM.YYYY",
		TimeFormat:     "HH:mm",
		DateTimeFormat: "DD.MM.YYYY HH:mm",
		DecimalPoint:   ",",
		ThousandsSep:   ".",
		Currency:       "EUR",
	},
	"es_ES": {
		Code:           "es_ES",
		Language:       "es",
		Country:        "ES",
		DateFormat:     "DD/MM/YYYY",
		TimeFormat:     "HH:mm",
		DateTimeFormat: "DD/MM/YYYY HH:mm",
		DecimalPoint:   ",",
		ThousandsSep:   ".",
		Currency:       "EUR",
	},
	"it_IT": {
		Code:           "it_IT",
		Language:       "it",
		Country:        "IT",
		DateFormat:     "DD/MM/YYYY",
		TimeFormat:     "HH:mm",
		DateTimeFormat: "DD/MM/YYYY HH:mm",
		DecimalPoint:   ",",
		ThousandsSep:   ".",
		Currency:       "EUR",
	},
	"pt_BR": {
		Code:           "pt_BR",
		Language:       "pt",
		Country:        "BR",
		DateFormat:     "DD/MM/YYYY",
		TimeFormat:     "HH:mm",
		DateTimeFormat: "DD/MM/YYYY HH:mm",
		DecimalPoint:   ",",
		ThousandsSep:   ".",
		Currency:       "BRL",
	},
	"ja_JP": {
		Code:           "ja_JP",
		Language:       "ja",
		Country:        "JP",
		DateFormat:     "YYYY/MM/DD",
		TimeFormat:     "HH:mm",
		DateTimeFormat: "YYYY/MM/DD HH:mm",
		DecimalPoint:   ".",
		ThousandsSep:   ",",
		Currency:       "JPY",
	},
	"zh_CN": {
		Code:           "zh_CN",
		Language:       "zh",
		Country:        "CN",
		DateFormat:     "YYYY-MM-DD",
		TimeFormat:     "HH:mm",
		DateTimeFormat: "YYYY-MM-DD HH:mm",
		DecimalPoint:   ".",
		ThousandsSep:   ",",
		Currency:       "CNY",
	},
	"nl_NL": {
		Code:           "nl_NL",
		Language:       "nl",
		Country:        "NL",
		DateFormat:     "DD-MM-YYYY",
		TimeFormat:     "HH:mm",
		DateTimeFormat: "DD-MM-YYYY HH:mm",
		DecimalPoint:   ",",
		ThousandsSep:   ".",
		Currency:       "EUR",
	},
	"ru_RU": {
		Code:           "ru_RU",
		Language:       "ru",
		Country:        "RU",
		DateFormat:     "DD.MM.YYYY",
		TimeFormat:     "HH:mm",
		DateTimeFormat: "DD.MM.YYYY HH:mm",
		DecimalPoint:   ",",
		ThousandsSep:   " ",
		Currency:       "RUB",
	},
}

// GetLocale returns locale information for a given language code
func GetLocale(langCode string) *Locale {
	if langCode == "" {
		langCode = "en_US"
	}

	if locale, ok := DefaultLocales[langCode]; ok {
		return locale
	}

	// Parse language code (e.g., "en_US" -> "en", "US")
	parts := strings.Split(langCode, "_")
	language := parts[0]
	country := ""
	if len(parts) > 1 {
		country = parts[1]
	}

	// Return default locale based on language
	// Default to en_US format if unknown
	baseLocale := DefaultLocales["en_US"]
	for _, l := range DefaultLocales {
		if l.Language == language {
			baseLocale = l
			break
		}
	}

	return &Locale{
		Code:           langCode,
		Language:       language,
		Country:        country,
		DateFormat:     baseLocale.DateFormat,
		TimeFormat:     baseLocale.TimeFormat,
		DateTimeFormat: baseLocale.DateTimeFormat,
		DecimalPoint:   baseLocale.DecimalPoint,
		ThousandsSep:   baseLocale.ThousandsSep,
		Currency:       baseLocale.Currency,
	}
}

// FormatDate formats a date according to locale
func FormatDate(t time.Time, locale *Locale) string {
	if locale == nil {
		locale = GetLocale("en_US")
	}

	year := t.Year()
	month := int(t.Month())
	day := t.Day()

	format := locale.DateFormat
	if format == "" {
		format = "MM/DD/YYYY"
	}

	format = strings.ReplaceAll(format, "YYYY", fmt.Sprintf("%04d", year))
	format = strings.ReplaceAll(format, "YY", fmt.Sprintf("%02d", year%100))
	format = strings.ReplaceAll(format, "MM", fmt.Sprintf("%02d", month))
	format = strings.ReplaceAll(format, "DD", fmt.Sprintf("%02d", day))

	return format
}

// FormatTime formats a time according to locale
func FormatTime(t time.Time, locale *Locale) string {
	if locale == nil {
		locale = GetLocale("en_US")
	}

	hour := t.Hour()
	minute := t.Minute()
	second := t.Second()

	format := locale.TimeFormat
	if format == "" {
		format = "HH:mm"
	}

	// Handle 12-hour format (AM/PM)
	if strings.Contains(format, "A") || strings.Contains(format, "a") {
		isPM := hour >= 12
		h12 := hour
		if h12 >= 12 {
			if h12 > 12 {
				h12 -= 12
			}
		}
		if h12 == 0 {
			h12 = 12
		}

		if isPM {
			format = strings.ReplaceAll(format, "A", "PM")
			format = strings.ReplaceAll(format, "a", "pm")
		} else {
			format = strings.ReplaceAll(format, "A", "AM")
			format = strings.ReplaceAll(format, "a", "am")
		}
		format = strings.ReplaceAll(format, "hh", fmt.Sprintf("%02d", h12))
	} else {
		format = strings.ReplaceAll(format, "HH", fmt.Sprintf("%02d", hour))
	}

	format = strings.ReplaceAll(format, "mm", fmt.Sprintf("%02d", minute))
	format = strings.ReplaceAll(format, "ss", fmt.Sprintf("%02d", second))

	return format
}

// FormatDateTime formats a date and time according to locale
func FormatDateTime(t time.Time, locale *Locale) string {
	if locale == nil {
		locale = GetLocale("en_US")
	}

	if locale.DateTimeFormat != "" {
		year := t.Year()
		month := int(t.Month())
		day := t.Day()
		hour := t.Hour()
		minute := t.Minute()
		second := t.Second()

		format := locale.DateTimeFormat
		format = strings.ReplaceAll(format, "YYYY", fmt.Sprintf("%04d", year))
		format = strings.ReplaceAll(format, "YY", fmt.Sprintf("%02d", year%100))
		format = strings.ReplaceAll(format, "MM", fmt.Sprintf("%02d", month))
		format = strings.ReplaceAll(format, "DD", fmt.Sprintf("%02d", day))

		if strings.Contains(format, "A") || strings.Contains(format, "a") {
			isPM := hour >= 12
			h12 := hour
			if h12 >= 12 {
				if h12 > 12 {
					h12 -= 12
				}
			}
			if h12 == 0 {
				h12 = 12
			}
			if isPM {
				format = strings.ReplaceAll(format, "A", "PM")
				format = strings.ReplaceAll(format, "a", "pm")
			} else {
				format = strings.ReplaceAll(format, "A", "AM")
				format = strings.ReplaceAll(format, "a", "am")
			}
			format = strings.ReplaceAll(format, "hh", fmt.Sprintf("%02d", h12))
		} else {
			format = strings.ReplaceAll(format, "HH", fmt.Sprintf("%02d", hour))
		}

		format = strings.ReplaceAll(format, "mm", fmt.Sprintf("%02d", minute))
		format = strings.ReplaceAll(format, "ss", fmt.Sprintf("%02d", second))

		return format
	}

	dateStr := FormatDate(t, locale)
	timeStr := FormatTime(t, locale)

	return fmt.Sprintf("%s %s", dateStr, timeStr)
}

// FormatNumber formats a number according to locale
func FormatNumber(num float64, decimals int, locale *Locale) string {
	if locale == nil {
		locale = GetLocale("en_US")
	}

	if decimals < 0 {
		decimals = 0
	}

	// Format with specified decimals
	format := fmt.Sprintf("%%.%df", decimals)
	str := fmt.Sprintf(format, num)

	// Split into integer and decimal parts
	parts := strings.Split(str, ".")
	intPart := parts[0]
	decPart := ""
	if len(parts) > 1 {
		decPart = parts[1]
	}

	// Handle negative sign
	isNegative := false
	if strings.HasPrefix(intPart, "-") {
		isNegative = true
		intPart = intPart[1:]
	}

	// Add thousands separator
	if locale.ThousandsSep != "" {
		var result strings.Builder
		for i, char := range intPart {
			if i > 0 && (len(intPart)-i)%3 == 0 {
				result.WriteString(locale.ThousandsSep)
			}
			result.WriteRune(char)
		}
		intPart = result.String()
	}

	if isNegative {
		intPart = "-" + intPart
	}

	// Combine with decimal separator
	if decPart != "" {
		decPoint := locale.DecimalPoint
		if decPoint == "" {
			decPoint = "."
		}
		return fmt.Sprintf("%s%s%s", intPart, decPoint, decPart)
	}

	return intPart
}

// FormatCurrency formats a currency amount according to locale
func FormatCurrency(amount float64, locale *Locale) string {
	if locale == nil {
		locale = GetLocale("en_US")
	}

	formatted := FormatNumber(amount, 2, locale)

	// Add currency symbol
	currencySymbols := map[string]string{
		"USD": "$",
		"EUR": "€",
		"GBP": "£",
		"JPY": "¥",
		"CNY": "¥",
		"BRL": "R$",
		"RUB": "₽",
	}

	symbol, ok := currencySymbols[locale.Currency]
	if !ok {
		if locale.Currency != "" {
			return fmt.Sprintf("%s %s", locale.Currency, formatted)
		}
		return formatted
	}

	// Some countries put symbol after amount with a space (e.g. FR, DE)
	if locale.Country == "FR" || locale.Country == "DE" {
		return fmt.Sprintf("%s %s", formatted, symbol)
	}

	return fmt.Sprintf("%s%s", symbol, formatted)
}

// GetSupportedLocales returns all supported locale configurations
func GetSupportedLocales() []*Locale {
	locales := make([]*Locale, 0, len(DefaultLocales))
	for _, locale := range DefaultLocales {
		locales = append(locales, locale)
	}
	return locales
}

// ParseDate parses a date string according to locale format
func ParseDate(dateStr string, locale *Locale) (time.Time, error) {
	if dateStr == "" {
		return time.Time{}, fmt.Errorf("empty date string")
	}

	if locale == nil {
		locale = GetLocale("en_US")
	}

	var localeLayout string
	switch locale.DateFormat {
	case "MM/DD/YYYY":
		localeLayout = "01/02/2006"
	case "DD/MM/YYYY":
		localeLayout = "02/01/2006"
	case "DD.MM.YYYY":
		localeLayout = "02.01.2006"
	case "YYYY-MM-DD":
		localeLayout = "2006-01-02"
	case "YYYY/MM/DD":
		localeLayout = "2006/01/02"
	case "DD-MM-YYYY":
		localeLayout = "02-01-2006"
	}

	var formats []string
	if localeLayout != "" {
		formats = append(formats, localeLayout)
	}

	formats = append(formats,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05Z",
		"2006-01-02",
		"01/02/2006",
		"02/01/2006",
		"02.01.2006",
		"2006/01/02",
		"02-01-2006",
	)

	for _, format := range formats {
		if t, err := time.Parse(format, dateStr); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("unable to parse date: %s", dateStr)
}
