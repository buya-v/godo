package i18n

import (
	"fmt"
	"strings"
	"time"
)

// Locale represents locale information
type Locale struct {
	Code          string // e.g., "en_US", "fr_FR"
	Language      string // e.g., "en", "fr"
	Country       string // e.g., "US", "FR"
	DateFormat    string // e.g., "MM/DD/YYYY", "DD/MM/YYYY"
	TimeFormat    string // e.g., "HH:mm", "hh:mm A"
	DateTimeFormat string // Combined format
	DecimalPoint  string // "." or ","
	ThousandsSep  string // "," or "."
	Currency      string // Currency code
}

// DefaultLocales contains default locale configurations
var DefaultLocales = map[string]*Locale{
	"en_US": {
		Code:          "en_US",
		Language:      "en",
		Country:       "US",
		DateFormat:    "MM/DD/YYYY",
		TimeFormat:    "hh:mm A",
		DateTimeFormat: "MM/DD/YYYY hh:mm A",
		DecimalPoint:  ".",
		ThousandsSep:  ",",
		Currency:      "USD",
	},
	"en_GB": {
		Code:          "en_GB",
		Language:      "en",
		Country:       "GB",
		DateFormat:    "DD/MM/YYYY",
		TimeFormat:    "HH:mm",
		DateTimeFormat: "DD/MM/YYYY HH:mm",
		DecimalPoint:  ".",
		ThousandsSep:  ",",
		Currency:      "GBP",
	},
	"fr_FR": {
		Code:          "fr_FR",
		Language:      "fr",
		Country:       "FR",
		DateFormat:    "DD/MM/YYYY",
		TimeFormat:    "HH:mm",
		DateTimeFormat: "DD/MM/YYYY HH:mm",
		DecimalPoint:  ",",
		ThousandsSep:  " ",
		Currency:      "EUR",
	},
	"de_DE": {
		Code:          "de_DE",
		Language:      "de",
		Country:       "DE",
		DateFormat:    "DD.MM.YYYY",
		TimeFormat:    "HH:mm",
		DateTimeFormat: "DD.MM.YYYY HH:mm",
		DecimalPoint:  ",",
		ThousandsSep:  ".",
		Currency:      "EUR",
	},
	"es_ES": {
		Code:          "es_ES",
		Language:      "es",
		Country:       "ES",
		DateFormat:    "DD/MM/YYYY",
		TimeFormat:    "HH:mm",
		DateTimeFormat: "DD/MM/YYYY HH:mm",
		DecimalPoint:  ",",
		ThousandsSep:  ".",
		Currency:      "EUR",
	},
	"it_IT": {
		Code:          "it_IT",
		Language:      "it",
		Country:       "IT",
		DateFormat:    "DD/MM/YYYY",
		TimeFormat:    "HH:mm",
		DateTimeFormat: "DD/MM/YYYY HH:mm",
		DecimalPoint:  ",",
		ThousandsSep:  ".",
		Currency:      "EUR",
	},
	"pt_BR": {
		Code:          "pt_BR",
		Language:      "pt",
		Country:       "BR",
		DateFormat:    "DD/MM/YYYY",
		TimeFormat:    "HH:mm",
		DateTimeFormat: "DD/MM/YYYY HH:mm",
		DecimalPoint:  ",",
		ThousandsSep:  ".",
		Currency:      "BRL",
	},
	"ja_JP": {
		Code:          "ja_JP",
		Language:      "ja",
		Country:       "JP",
		DateFormat:    "YYYY/MM/DD",
		TimeFormat:    "HH:mm",
		DateTimeFormat: "YYYY/MM/DD HH:mm",
		DecimalPoint:  ".",
		ThousandsSep:  ",",
		Currency:      "JPY",
	},
	"zh_CN": {
		Code:          "zh_CN",
		Language:      "zh",
		Country:       "CN",
		DateFormat:    "YYYY-MM-DD",
		TimeFormat:    "HH:mm",
		DateTimeFormat: "YYYY-MM-DD HH:mm",
		DecimalPoint:  ".",
		ThousandsSep:  ",",
		Currency:      "CNY",
	},
	"nl_NL": {
		Code:          "nl_NL",
		Language:      "nl",
		Country:       "NL",
		DateFormat:    "DD-MM-YYYY",
		TimeFormat:    "HH:mm",
		DateTimeFormat: "DD-MM-YYYY HH:mm",
		DecimalPoint:  ",",
		ThousandsSep:  ".",
		Currency:      "EUR",
	},
	"ru_RU": {
		Code:          "ru_RU",
		Language:      "ru",
		Country:       "RU",
		DateFormat:    "DD.MM.YYYY",
		TimeFormat:    "HH:mm",
		DateTimeFormat: "DD.MM.YYYY HH:mm",
		DecimalPoint:  ",",
		ThousandsSep:  " ",
		Currency:      "RUB",
	},
}

// GetLocale returns locale information for a given language code
func GetLocale(langCode string) *Locale {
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
	return &Locale{
		Code:          langCode,
		Language:      language,
		Country:       country,
		DateFormat:    baseLocale.DateFormat,
		TimeFormat:    baseLocale.TimeFormat,
		DateTimeFormat: baseLocale.DateTimeFormat,
		DecimalPoint:  baseLocale.DecimalPoint,
		ThousandsSep:  baseLocale.ThousandsSep,
		Currency:      baseLocale.Currency,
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
	format = strings.ReplaceAll(format, "YYYY", fmt.Sprintf("%04d", year))
	format = strings.ReplaceAll(format, "MM", fmt.Sprintf("%02d", month))
	format = strings.ReplaceAll(format, "DD", fmt.Sprintf("%02d", day))
	format = strings.ReplaceAll(format, "YY", fmt.Sprintf("%02d", year%100))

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

	// Handle 12-hour format (AM/PM)
	if strings.Contains(format, "A") {
		ampm := "AM"
		if hour >= 12 {
			ampm = "PM"
			if hour > 12 {
				hour -= 12
			}
		}
		if hour == 0 {
			hour = 12
		}
		format = strings.ReplaceAll(format, "A", ampm)
		format = strings.ReplaceAll(format, "hh", fmt.Sprintf("%02d", hour))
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

	dateStr := FormatDate(t, locale)
	timeStr := FormatTime(t, locale)

	return fmt.Sprintf("%s %s", dateStr, timeStr)
}

// FormatNumber formats a number according to locale
func FormatNumber(num float64, decimals int, locale *Locale) string {
	if locale == nil {
		locale = GetLocale("en_US")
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

	// Add thousands separator
	if locale.ThousandsSep != "" {
		// Add separator every 3 digits from right
		var result strings.Builder
		for i, char := range intPart {
			if i > 0 && (len(intPart)-i)%3 == 0 {
				result.WriteString(locale.ThousandsSep)
			}
			result.WriteRune(char)
		}
		intPart = result.String()
	}

	// Combine with decimal separator
	if decPart != "" {
		return fmt.Sprintf("%s%s%s", intPart, locale.DecimalPoint, decPart)
	}

	return intPart
}

// FormatCurrency formats a currency amount according to locale
func FormatCurrency(amount float64, locale *Locale) string {
	if locale == nil {
		locale = GetLocale("en_US")
	}

	formatted := FormatNumber(amount, 2, locale)

	// Add currency symbol (simplified - in production, use proper currency symbols)
	currencySymbols := map[string]string{
		"USD": "$",
		"EUR": "€",
		"GBP": "£",
		"JPY": "¥",
		"CNY": "¥",
		"BRL": "R$",
		"RUB": "₽",
	}

	symbol := currencySymbols[locale.Currency]
	if symbol == "" {
		symbol = locale.Currency + " "
	}

	// Some currencies put symbol after (e.g., EUR in some locales)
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
	if locale == nil {
		locale = GetLocale("en_US")
	}

	// This is a simplified parser - in production, use a proper date parsing library
	// For now, try common formats
	formats := []string{
		"2006-01-02",
		"01/02/2006",
		"02/01/2006",
		"02.01.2006",
		"2006-01-02T15:04:05Z07:00",
	}

	for _, format := range formats {
		if t, err := time.Parse(format, dateStr); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("unable to parse date: %s", dateStr)
}

