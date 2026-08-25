package i18n

import (
	"testing"
	"time"
)

func TestGetLocale_KnownLocales(t *testing.T) {
	tests := []struct {
		code     string
		expected string
		currency string
	}{
		{"en_US", "en_US", "USD"},
		{"en_GB", "en_GB", "GBP"},
		{"fr_FR", "fr_FR", "EUR"},
		{"de_DE", "de_DE", "EUR"},
		{"es_ES", "es_ES", "EUR"},
	}

	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			locale := GetLocale(tt.code)
			if locale.Code != tt.expected {
				t.Errorf("expected code %s, got %s", tt.expected, locale.Code)
			}
			if locale.Currency != tt.currency {
				t.Errorf("expected currency %s, got %s", tt.currency, locale.Currency)
			}
		})
	}
}

func TestGetLocale_UnknownLocale(t *testing.T) {
	locale := GetLocale("ko_KR") // Korean - not in default locales

	if locale.Code != "ko_KR" {
		t.Errorf("expected code ko_KR, got %s", locale.Code)
	}
	if locale.Language != "ko" {
		t.Errorf("expected language ko, got %s", locale.Language)
	}
	if locale.Country != "KR" {
		t.Errorf("expected country KR, got %s", locale.Country)
	}
	// Should use en_US defaults
	if locale.Currency != "USD" {
		t.Errorf("expected currency USD (default), got %s", locale.Currency)
	}
}

func TestGetLocale_LanguageOnly(t *testing.T) {
	locale := GetLocale("pt")

	if locale.Code != "pt" {
		t.Errorf("expected code pt, got %s", locale.Code)
	}
	if locale.Language != "pt" {
		t.Errorf("expected language pt, got %s", locale.Language)
	}
	if locale.Country != "" {
		t.Errorf("expected empty country, got %s", locale.Country)
	}
}

func TestFormatDate(t *testing.T) {
	// Fixed date for testing
	date := time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		locale   *Locale
		expected string
	}{
		{"en_US", GetLocale("en_US"), "03/15/2024"},
		{"en_GB", GetLocale("en_GB"), "15/03/2024"},
		{"fr_FR", GetLocale("fr_FR"), "15/03/2024"},
		{"de_DE", GetLocale("de_DE"), "15.03.2024"},
		{"nil locale", nil, "03/15/2024"}, // defaults to en_US
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormatDate(date, tt.locale)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestFormatTime(t *testing.T) {
	tests := []struct {
		name     string
		time     time.Time
		locale   *Locale
		expected string
	}{
		{
			name:     "en_US morning",
			time:     time.Date(2024, 1, 1, 9, 30, 0, 0, time.UTC),
			locale:   GetLocale("en_US"),
			expected: "09:30 AM",
		},
		{
			name:     "en_US afternoon",
			time:     time.Date(2024, 1, 1, 14, 45, 0, 0, time.UTC),
			locale:   GetLocale("en_US"),
			expected: "02:45 PM",
		},
		{
			name:     "en_US midnight",
			time:     time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			locale:   GetLocale("en_US"),
			expected: "12:00 AM",
		},
		{
			name:     "en_US noon",
			time:     time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC),
			locale:   GetLocale("en_US"),
			expected: "12:00 PM",
		},
		{
			name:     "en_GB 24-hour",
			time:     time.Date(2024, 1, 1, 14, 45, 0, 0, time.UTC),
			locale:   GetLocale("en_GB"),
			expected: "14:45",
		},
		{
			name:     "fr_FR 24-hour",
			time:     time.Date(2024, 1, 1, 9, 5, 0, 0, time.UTC),
			locale:   GetLocale("fr_FR"),
			expected: "09:05",
		},
		{
			name:     "nil locale",
			time:     time.Date(2024, 1, 1, 10, 30, 0, 0, time.UTC),
			locale:   nil,
			expected: "10:30 AM",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormatTime(tt.time, tt.locale)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestFormatDateTime(t *testing.T) {
	datetime := time.Date(2024, 3, 15, 14, 30, 0, 0, time.UTC)

	tests := []struct {
		name     string
		locale   *Locale
		expected string
	}{
		{"en_US", GetLocale("en_US"), "03/15/2024 02:30 PM"},
		{"en_GB", GetLocale("en_GB"), "15/03/2024 14:30"},
		{"de_DE", GetLocale("de_DE"), "15.03.2024 14:30"},
		{"nil locale", nil, "03/15/2024 02:30 PM"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormatDateTime(datetime, tt.locale)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestFormatNumber(t *testing.T) {
	tests := []struct {
		name     string
		num      float64
		decimals int
		locale   *Locale
		expected string
	}{
		{"simple en_US", 1234.56, 2, GetLocale("en_US"), "1,234.56"},
		{"no decimals", 1234.0, 0, GetLocale("en_US"), "1,234"},
		{"large number", 1234567.89, 2, GetLocale("en_US"), "1,234,567.89"},
		{"small number", 12.34, 2, GetLocale("en_US"), "12.34"},
		{"fr_FR comma decimal", 1234.56, 2, GetLocale("fr_FR"), "1 234,56"},
		{"de_DE dot thousands", 1234.56, 2, GetLocale("de_DE"), "1.234,56"},
		{"nil locale", 1234.56, 2, nil, "1,234.56"},
		{"zero", 0.0, 2, GetLocale("en_US"), "0.00"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormatNumber(tt.num, tt.decimals, tt.locale)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestFormatCurrency(t *testing.T) {
	tests := []struct {
		name     string
		amount   float64
		locale   *Locale
		expected string
	}{
		{"USD", 1234.56, GetLocale("en_US"), "$1,234.56"},
		{"GBP", 1234.56, GetLocale("en_GB"), "£1,234.56"},
		{"EUR France", 1234.56, GetLocale("fr_FR"), "1 234,56 €"},
		{"EUR Germany", 1234.56, GetLocale("de_DE"), "1.234,56 €"},
		{"nil locale", 1234.56, nil, "$1,234.56"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormatCurrency(tt.amount, tt.locale)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestFormatCurrency_UnknownCurrency(t *testing.T) {
	locale := &Locale{
		Code:         "xx_XX",
		Currency:     "XYZ",
		DecimalPoint: ".",
		ThousandsSep: ",",
	}

	result := FormatCurrency(100.00, locale)
	// Should use currency code as prefix
	if result != "XYZ 100.00" {
		t.Errorf("expected 'XYZ 100.00', got %s", result)
	}
}

func TestParseDate(t *testing.T) {
	tests := []struct {
		name     string
		dateStr  string
		expected time.Time
		hasError bool
	}{
		{
			name:     "ISO format",
			dateStr:  "2024-03-15",
			expected: time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC),
		},
		{
			name:     "US format",
			dateStr:  "03/15/2024",
			expected: time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC),
		},
		{
			name:     "EU format",
			dateStr:  "15/03/2024",
			expected: time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC),
		},
		{
			name:     "DE format",
			dateStr:  "15.03.2024",
			expected: time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC),
		},
		{
			name:     "ISO with timezone",
			dateStr:  "2024-03-15T10:30:00Z",
			expected: time.Date(2024, 3, 15, 10, 30, 0, 0, time.UTC),
		},
		{
			name:     "invalid format",
			dateStr:  "not a date",
			hasError: true,
		},
		{
			name:     "empty string",
			dateStr:  "",
			hasError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParseDate(tt.dateStr, nil)

			if tt.hasError {
				if err == nil {
					t.Errorf("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if !result.Equal(tt.expected) {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestParseDate_WithLocale(t *testing.T) {
	locale := GetLocale("de_DE")
	result, err := ParseDate("15.03.2024", locale)

	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	expected := time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC)
	if !result.Equal(expected) {
		t.Errorf("expected %v, got %v", expected, result)
	}
}

func TestDefaultLocales(t *testing.T) {
	// Verify all default locales have required fields
	for code, locale := range DefaultLocales {
		t.Run(code, func(t *testing.T) {
			if locale.Code == "" {
				t.Error("Code should not be empty")
			}
			if locale.Language == "" {
				t.Error("Language should not be empty")
			}
			if locale.DateFormat == "" {
				t.Error("DateFormat should not be empty")
			}
			if locale.TimeFormat == "" {
				t.Error("TimeFormat should not be empty")
			}
			if locale.Currency == "" {
				t.Error("Currency should not be empty")
			}
		})
	}
}

func TestLocaleStruct(t *testing.T) {
	locale := &Locale{
		Code:           "test_XX",
		Language:       "test",
		Country:        "XX",
		DateFormat:     "YYYY-MM-DD",
		TimeFormat:     "HH:mm:ss",
		DateTimeFormat: "YYYY-MM-DD HH:mm:ss",
		DecimalPoint:   ".",
		ThousandsSep:   ",",
		Currency:       "TST",
	}

	if locale.Code != "test_XX" {
		t.Errorf("expected code test_XX, got %s", locale.Code)
	}
	if locale.Language != "test" {
		t.Errorf("expected language test, got %s", locale.Language)
	}
}

func TestFormatNumber_NegativeAndDecimals(t *testing.T) {
	tests := []struct {
		name     string
		num      float64
		decimals int
		locale   *Locale
		expected string
	}{
		{"negative small", -50.25, 2, GetLocale("en_US"), "-50.25"},
		{"negative 3-digit", -100.5, 1, GetLocale("en_US"), "-100.5"},
		{"negative thousands", -1234.56, 2, GetLocale("en_US"), "-1,234.56"},
		{"negative millions", -1234567.89, 2, GetLocale("en_US"), "-1,234,567.89"},
		{"negative fr_FR", -1234.56, 2, GetLocale("fr_FR"), "-1 234,56"},
		{"negative de_DE", -1234.56, 2, GetLocale("de_DE"), "-1.234,56"},
		{"negative decimals 0", -1234.0, 0, GetLocale("en_US"), "-1,234"},
		{"negative decimals 0 3-digit", -500.0, 0, GetLocale("en_US"), "-500"},
		{"decimals negative input", 123.456, -1, GetLocale("en_US"), "123"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormatNumber(tt.num, tt.decimals, tt.locale)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestFormatCurrency_AllLocales(t *testing.T) {
	tests := []struct {
		localeCode string
		amount     float64
		expected   string
	}{
		{"en_US", 100.50, "$100.50"},
		{"en_GB", 100.50, "£100.50"},
		{"fr_FR", 100.50, "100,50 €"},
		{"de_DE", 100.50, "100,50 €"},
		{"ja_JP", 100.00, "¥100.00"},
		{"zh_CN", 100.50, "¥100.50"},
		{"pt_BR", 100.50, "R$100,50"},
	}

	for _, tt := range tests {
		t.Run(tt.localeCode, func(t *testing.T) {
			locale := GetLocale(tt.localeCode)
			result := FormatCurrency(tt.amount, locale)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestGetLocale_Empty(t *testing.T) {
	locale := GetLocale("")
	if locale.Code != "en_US" {
		t.Errorf("expected en_US for empty string, got %s", locale.Code)
	}
}
