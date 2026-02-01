package sequence

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
)

// getTestPool returns a test DB pool, skipping if unavailable
func getTestPool(t *testing.T) *db.Pool {
	t.Helper()
	pool := testutil.SharedTestDB(t)
	return pool
}

func TestFormatNumber(t *testing.T) {
	t.Parallel()
	svc := &SequenceService{}

	tests := []struct {
		name     string
		seq      SequenceInfo
		date     time.Time
		expected string
	}{
		{
			"basic padding 5",
			SequenceInfo{Padding: 5, NumberNext: 1},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"00001",
		},
		{
			"padding 3",
			SequenceInfo{Padding: 3, NumberNext: 42},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"042",
		},
		{
			"zero padding",
			SequenceInfo{Padding: 0, NumberNext: 7},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"7",
		},
		{
			"with prefix",
			SequenceInfo{Prefix: "INV/", Padding: 5, NumberNext: 1},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"INV/00001",
		},
		{
			"with suffix",
			SequenceInfo{Suffix: "/END", Padding: 4, NumberNext: 99},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"0099/END",
		},
		{
			"with prefix and suffix",
			SequenceInfo{Prefix: "SO/", Suffix: "/A", Padding: 6, NumberNext: 123},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"SO/000123/A",
		},
		{
			"prefix with year pattern",
			SequenceInfo{Prefix: "INV/%(year)s/", Padding: 4, NumberNext: 1},
			time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC),
			"INV/2026/0001",
		},
		{
			"prefix with month and year",
			SequenceInfo{Prefix: "%(year)s/%(month)s/", Padding: 3, NumberNext: 5},
			time.Date(2026, 7, 20, 0, 0, 0, 0, time.UTC),
			"2026/07/005",
		},
		{
			"large number exceeds padding",
			SequenceInfo{Padding: 3, NumberNext: 99999},
			time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			"99999",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := svc.formatNumber(tt.seq, tt.date)
			if result != tt.expected {
				t.Errorf("formatNumber() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestSubstituteDatePatterns(t *testing.T) {
	t.Parallel()
	svc := &SequenceService{}
	// 2026-03-15 14:30:05 is a Saturday in week 11, day 74
	date := time.Date(2026, 3, 15, 14, 30, 5, 0, time.UTC)

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"year 4-digit", "%(year)s", "2026"},
		{"year 2-digit", "%(y)s", "26"},
		{"month", "%(month)s", "03"},
		{"day", "%(day)s", "15"},
		{"day of year", "%(doy)s", "074"},
		{"week of year", "%(woy)s", "11"},
		{"hour 24h", "%(h24)s", "14"},
		{"minute", "%(min)s", "30"},
		{"second", "%(sec)s", "05"},
		{"no pattern", "plain text", "plain text"},
		{"empty string", "", ""},
		{"multiple patterns", "%(year)s-%(month)s", "2026-03"},
		{"mixed text and patterns", "INV/%(year)s/%(month)s/", "INV/2026/03/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := svc.substituteDatePatterns(tt.input, date)
			if result != tt.expected {
				t.Errorf("substituteDatePatterns(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestWeekOfYear(t *testing.T) {
	t.Parallel()
	svc := &SequenceService{}

	tests := []struct {
		name     string
		date     time.Time
		expected int
	}{
		{"first week Jan", time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), 2},
		{"mid year", time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC), 25},
		{"last week Dec", time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), 53},
		{"Jan 1 2026", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := svc.weekOfYear(tt.date)
			if result != tt.expected {
				t.Errorf("weekOfYear(%v) = %d, want %d", tt.date, result, tt.expected)
			}
		})
	}
}

func TestNewSequenceService(t *testing.T) {
	t.Parallel()
	svc := NewSequenceService(nil)
	if svc == nil {
		t.Fatal("NewSequenceService should return non-nil")
	}
	if svc.dbPool != nil {
		t.Error("Expected nil dbPool")
	}
}

func TestIntegration_CreateAndGetSequence(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.seq.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "Test Sequence",
		Code:            code,
		Prefix:          "TST/",
		Suffix:          "",
		Padding:         5,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          true,
	}

	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	if id <= 0 {
		t.Error("Expected positive ID")
	}

	// Get it back
	got, err := svc.GetSequence(ctx, code)
	if err != nil {
		t.Fatalf("GetSequence() error = %v", err)
	}
	if got.Code != code {
		t.Errorf("Code = %q, want %q", got.Code, code)
	}
	if got.Prefix != "TST/" {
		t.Errorf("Prefix = %q, want %q", got.Prefix, "TST/")
	}
	if got.Padding != 5 {
		t.Errorf("Padding = %d, want 5", got.Padding)
	}

	// Cleanup
	_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE code = $1", code)
}

func TestIntegration_NextByCode(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.next.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "Next Test",
		Code:            code,
		Prefix:          "N/",
		Padding:         3,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          true,
	}

	_, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE code = $1", code)
	}()

	// Get first number
	num1, err := svc.NextByCode(ctx, code)
	if err != nil {
		t.Fatalf("NextByCode() error = %v", err)
	}
	if num1 != "N/001" {
		t.Errorf("First number = %q, want %q", num1, "N/001")
	}

	// Get second number
	num2, err := svc.NextByCode(ctx, code)
	if err != nil {
		t.Fatalf("NextByCode() error = %v", err)
	}
	if num2 != "N/002" {
		t.Errorf("Second number = %q, want %q", num2, "N/002")
	}
}

func TestIntegration_ResetSequence(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.reset.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "Reset Test",
		Code:            code,
		Padding:         4,
		NumberNext:      100,
		NumberIncrement: 1,
		Active:          true,
	}

	_, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE code = $1", code)
	}()

	err = svc.ResetSequence(ctx, code, 1)
	if err != nil {
		t.Fatalf("ResetSequence() error = %v", err)
	}

	num, err := svc.NextByCode(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	if num != "0001" {
		t.Errorf("After reset, number = %q, want %q", num, "0001")
	}
}

func TestIntegration_NextByCodeNotFound(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	_, err := svc.NextByCode(ctx, "nonexistent.sequence.code")
	if err == nil {
		t.Error("Expected error for nonexistent sequence code")
	}
}

func TestGetSequenceServiceOrNil(t *testing.T) {
	// Save and restore global
	old := globalSequenceService
	defer func() { globalSequenceService = old }()

	globalSequenceService = nil
	if svc := GetSequenceServiceOrNil(); svc != nil {
		t.Error("Expected nil when not initialized")
	}

	globalSequenceService = &SequenceService{}
	if svc := GetSequenceServiceOrNil(); svc == nil {
		t.Error("Expected non-nil when initialized")
	}
}

func TestIntegration_ListSequences(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.list.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "List Test",
		Code:            code,
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          true,
	}

	_, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE code = $1", code)
	}()

	sequences, err := svc.ListSequences(ctx)
	if err != nil {
		t.Fatalf("ListSequences() error = %v", err)
	}
	if len(sequences) < 1 {
		t.Error("Expected at least 1 sequence")
	}

	found := false
	for _, s := range sequences {
		if s.Code == code {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Expected to find sequence %q in list", code)
	}
}

func TestIntegration_UpdateSequence(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.update.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "Update Test",
		Code:            code,
		Prefix:          "OLD/",
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          true,
	}

	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE code = $1", code)
	}()

	// Update
	updated := &SequenceInfo{
		Name:            "Updated Sequence",
		Prefix:          "NEW/",
		Padding:         6,
		NumberIncrement: 2,
		Active:          true,
	}
	err = svc.UpdateSequence(ctx, id, updated)
	if err != nil {
		t.Fatalf("UpdateSequence() error = %v", err)
	}

	// Verify
	got, err := svc.GetSequence(ctx, code)
	if err != nil {
		t.Fatalf("GetSequence() error = %v", err)
	}
	if got.Prefix != "NEW/" {
		t.Errorf("Prefix = %q, want 'NEW/'", got.Prefix)
	}
	if got.Name != "Updated Sequence" {
		t.Errorf("Name = %q, want 'Updated Sequence'", got.Name)
	}
}

func TestIntegration_UpdateSequence_NotFound(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	err := svc.UpdateSequence(ctx, 999999999, &SequenceInfo{Name: "test"})
	if err == nil {
		t.Error("Expected error for nonexistent sequence")
	}
}

func TestInitSequenceService(t *testing.T) {
	old := globalSequenceService
	defer func() { globalSequenceService = old }()

	InitSequenceService(nil)
	if globalSequenceService == nil {
		t.Error("Expected globalSequenceService to be set")
	}
}

func TestGetSequenceService_Panic(t *testing.T) {
	old := globalSequenceService
	defer func() { globalSequenceService = old }()

	globalSequenceService = nil
	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected panic when globalSequenceService is nil")
		}
	}()
	GetSequenceService()
}
