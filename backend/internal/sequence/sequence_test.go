package sequence

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
)

// getTestPool returns a test DB pool, skipping if unavailable
func getTestPool(t *testing.T) *db.Pool {
	t.Helper()
	pool := testutil.SharedTestDB(t)
	if pool != nil {
		_, _ = pool.Exec(context.Background(), "ALTER TABLE ir_sequence DROP CONSTRAINT IF EXISTS ir_sequence_code_key")
		_, _ = pool.Exec(context.Background(), "ALTER TABLE ir_sequence DROP CONSTRAINT IF EXISTS ir_sequence_name_key")
	}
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
			"padding 1",
			SequenceInfo{Padding: 1, NumberNext: 1},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"1",
		},
		{
			"padding 3",
			SequenceInfo{Padding: 3, NumberNext: 42},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"042",
		},
		{
			"padding 8",
			SequenceInfo{Padding: 8, NumberNext: 789},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"00000789",
		},
		{
			"zero padding",
			SequenceInfo{Padding: 0, NumberNext: 7},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"7",
		},
		{
			"negative padding",
			SequenceInfo{Padding: -1, NumberNext: 15},
			time.Date(2026, 1, 15, 10, 30, 45, 0, time.UTC),
			"15",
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
			"prefix and suffix with multiple date patterns",
			SequenceInfo{Prefix: "INV/%(year)s-%(month)s/", Suffix: "-%(day)s/%(woy)s", Padding: 4, NumberNext: 88},
			time.Date(2026, 8, 26, 14, 0, 0, 0, time.UTC),
			"INV/2026-08/0088-26/35",
		},
		{
			"large number exceeds padding",
			SequenceInfo{Padding: 3, NumberNext: 99999},
			time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			"99999",
		},
		{
			"number is zero",
			SequenceInfo{Prefix: "DOC-", Padding: 4, NumberNext: 0},
			time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			"DOC-0000",
		},
		{
			"special characters in prefix and suffix",
			SequenceInfo{Prefix: "[#REF:", Suffix: "#]", Padding: 3, NumberNext: 7},
			time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			"[#REF:007#]",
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
	// 2026-03-15 14:30:05 is a Sunday in week 11, day 74
	date := time.Date(2026, 3, 15, 14, 30, 5, 0, time.UTC)

	tests := []struct {
		name     string
		input    string
		date     time.Time
		expected string
	}{
		{"year 4-digit", "%(year)s", date, "2026"},
		{"year 2-digit", "%(y)s", date, "26"},
		{"month 2-digit", "%(month)s", date, "03"},
		{"day 2-digit", "%(day)s", date, "15"},
		{"day of year 3-digit", "%(doy)s", date, "074"},
		{"week of year 2-digit", "%(woy)s", date, "11"},
		{"hour 24h", "%(h24)s", date, "14"},
		{"hour 12h", "%(h12)s", date, "02"},
		{"minute", "%(min)s", date, "30"},
		{"second", "%(sec)s", date, "05"},
		{"range year", "%(range_year)s", date, "2026"},
		{"range month", "%(range_month)s", date, "03"},
		{"no pattern", "plain text", date, "plain text"},
		{"empty string", "", date, ""},
		{"multiple patterns", "%(year)s-%(month)s", date, "2026-03"},
		{"mixed text and patterns", "INV/%(year)s/%(month)s/", date, "INV/2026/03/"},
		{"all patterns in single string", "%(year)s-%(y)s-%(month)s-%(day)s-%(doy)s-%(woy)s-%(h24)s:%(min)s:%(sec)s", date, "2026-26-03-15-074-11-14:30:05"},
		{"repeated patterns", "%(year)s/%(year)s/%(y)s/%(y)s", date, "2026/2026/26/26"},
		{"unknown pattern unchanged", "%(unknown)s-%(invalid)s", date, "%(unknown)s-%(invalid)s"},
		{
			name:     "leap year day Feb 29",
			input:    "%(year)s-%(month)s-%(day)s (doy: %(doy)s)",
			date:     time.Date(2024, 2, 29, 9, 5, 1, 0, time.UTC),
			expected: "2024-02-29 (doy: 060)",
		},
		{
			name:     "midnight Jan 1 start of year",
			input:    "%(year)s/%(month)s/%(day)s %(h24)s:%(min)s:%(sec)s doy:%(doy)s woy:%(woy)s",
			date:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			expected: "2026/01/01 00:00:00 doy:001 woy:01",
		},
		{
			name:     "end of year Dec 31 23:59:59",
			input:    "%(year)s/%(month)s/%(day)s %(h24)s:%(min)s:%(sec)s doy:%(doy)s",
			date:     time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC),
			expected: "2026/12/31 23:59:59 doy:365",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := svc.substituteDatePatterns(tt.input, tt.date)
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
		{"first week Jan 2026", time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), 2},
		{"mid year June 2026", time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC), 25},
		{"last week Dec 2026", time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), 53},
		{"Jan 1 2026", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 1},
		{"Jan 1 2024", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 1},
		{"Dec 31 2024", time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC), 1},
		{"Dec 31 2025", time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC), 1},
		{"Dec 31 2020", time.Date(2020, 12, 31, 0, 0, 0, 0, time.UTC), 53},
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

func TestGlobalSequenceService(t *testing.T) {
	// Save original and restore on cleanup
	old := globalSequenceService
	defer func() { globalSequenceService = old }()

	// Test nil state
	globalSequenceService = nil
	if svc := GetSequenceServiceOrNil(); svc != nil {
		t.Errorf("GetSequenceServiceOrNil() = %v, want nil", svc)
	}

	// Test panic when getting uninitialized global service
	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Error("Expected panic from GetSequenceService() when not initialized")
			}
			expectedErrMsg := "sequence service not initialized, call InitSequenceService() first"
			if r != expectedErrMsg {
				t.Errorf("panic message = %v, want %q", r, expectedErrMsg)
			}
		}()
		GetSequenceService()
	}()

	// Test InitSequenceService
	InitSequenceService(nil)
	if globalSequenceService == nil {
		t.Fatal("Expected globalSequenceService to be non-nil after InitSequenceService")
	}

	// Test GetSequenceService when initialized
	svc := GetSequenceService()
	if svc == nil {
		t.Error("GetSequenceService() returned nil, expected valid service")
	}

	// Test GetSequenceServiceOrNil when initialized
	svcOrNil := GetSequenceServiceOrNil()
	if svcOrNil != svc {
		t.Errorf("GetSequenceServiceOrNil() = %v, want %v", svcOrNil, svc)
	}
}

func TestIntegration_CreateWithCompany(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	// Create a test company
	var companyID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_company (name, email, active, create_date, write_date)
		VALUES ($1, $2, TRUE, NOW(), NOW())
		RETURNING id
	`, fmt.Sprintf("Seq Test Co %d", time.Now().UnixNano()), "seq_co@example.com").Scan(&companyID)
	if err != nil {
		t.Fatalf("Failed to create test company: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM res_company WHERE id = $1", companyID)
	}()

	code := fmt.Sprintf("test.company.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "Company Sequence",
		Code:            code,
		Prefix:          "CO/",
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 1,
		OrganisationID:  &companyID,
		Active:          true,
	}

	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	}()

	got, err := svc.GetSequence(ctx, code)
	if err != nil {
		t.Fatalf("GetSequence() error = %v", err)
	}
	if got.OrganisationID == nil || *got.OrganisationID != companyID {
		t.Errorf("CompanyID = %v, want %d", got.OrganisationID, companyID)
	}
}

func TestIntegration_NextByCode_InactiveSequence(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.inactive.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "Inactive Sequence",
		Code:            code,
		Prefix:          "INA/",
		Padding:         3,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          false, // Inactive!
	}

	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	}()

	// NextByCode should fail for inactive sequences
	num, err := svc.NextByCode(ctx, code)
	if err == nil {
		t.Errorf("Expected error for inactive sequence, got number %q", num)
	}
}

func TestIntegration_NextByCodeForCompany(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	// Create 2 test companies
	var company1ID, company2ID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_company (name, email, active, create_date, write_date)
		VALUES ($1, 'co1@example.com', TRUE, NOW(), NOW())
		RETURNING id
	`, fmt.Sprintf("Company 1 %d", time.Now().UnixNano())).Scan(&company1ID)
	if err != nil {
		t.Fatalf("Create Company 1 error = %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM res_company WHERE id = $1", company1ID) }()

	err = pool.QueryRow(ctx, `
		INSERT INTO res_company (name, email, active, create_date, write_date)
		VALUES ($1, 'co2@example.com', TRUE, NOW(), NOW())
		RETURNING id
	`, fmt.Sprintf("Company 2 %d", time.Now().UnixNano())).Scan(&company2ID)
	if err != nil {
		t.Fatalf("Create Company 2 error = %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM res_company WHERE id = $1", company2ID) }()

	code := fmt.Sprintf("multi.co.seq.%d", time.Now().UnixNano())

	// 1. Create Global sequence for this code
	globalSeq := &SequenceInfo{
		Name:            "Global Sequence",
		Code:            code,
		Prefix:          "GLOB/",
		Padding:         4,
		NumberNext:      100,
		NumberIncrement: 1,
		OrganisationID:  nil,
		Active:          true,
	}
	gID, err := svc.CreateSequence(ctx, globalSeq)
	if err != nil {
		t.Fatalf("Create global sequence error = %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", gID) }()

	// 2. Create Company1-specific sequence for the same code
	co1Seq := &SequenceInfo{
		Name:            "Company 1 Sequence",
		Code:            code,
		Prefix:          "CO1/",
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 1,
		OrganisationID:  &company1ID,
		Active:          true,
	}
	c1ID, err := svc.CreateSequence(ctx, co1Seq)
	if err != nil {
		t.Fatalf("Create Company 1 sequence error = %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", c1ID) }()

	// Test 1: Request with company 1 -> must pick Company 1 sequence
	num1, err := svc.NextByCodeForOrganisation(ctx, code, &company1ID)
	if err != nil {
		t.Fatalf("NextByCodeForCompany(co1) error = %v", err)
	}
	if num1 != "CO1/0001" {
		t.Errorf("Expected 'CO1/0001' for company 1, got %q", num1)
	}

	// Test 2: Request with company 2 -> must fallback to Global sequence (since no co2 sequence exists)
	num2, err := svc.NextByCodeForOrganisation(ctx, code, &company2ID)
	if err != nil {
		t.Fatalf("NextByCodeForCompany(co2) error = %v", err)
	}
	if num2 != "GLOB/0100" {
		t.Errorf("Expected 'GLOB/0100' fallback for company 2, got %q", num2)
	}

	// Test 3: Request with company 2 again -> increments Global sequence
	num3, err := svc.NextByCodeForOrganisation(ctx, code, &company2ID)
	if err != nil {
		t.Fatalf("NextByCodeForCompany(co2) error = %v", err)
	}
	if num3 != "GLOB/0101" {
		t.Errorf("Expected 'GLOB/0101' for company 2 fallback, got %q", num3)
	}

	// Test 4: Global-only sequence code (no company-specific sequence exists)
	globalOnlyCode := fmt.Sprintf("global.only.%d", time.Now().UnixNano())
	goID, err := svc.CreateSequence(ctx, &SequenceInfo{
		Name:            "Global Only Sequence",
		Code:            globalOnlyCode,
		Prefix:          "GONLY/",
		Padding:         3,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          true,
	})
	if err != nil {
		t.Fatalf("Create global only sequence error = %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", goID) }()

	// NextByCode with nil company
	gNum1, err := svc.NextByCode(ctx, globalOnlyCode)
	if err != nil {
		t.Fatalf("NextByCode error = %v", err)
	}
	if gNum1 != "GONLY/001" {
		t.Errorf("Expected 'GONLY/001', got %q", gNum1)
	}

	// NextByCodeForCompany with company 1 on global-only code -> falls back to global
	gNum2, err := svc.NextByCodeForOrganisation(ctx, globalOnlyCode, &company1ID)
	if err != nil {
		t.Fatalf("NextByCodeForCompany error = %v", err)
	}
	if gNum2 != "GONLY/002" {
		t.Errorf("Expected 'GONLY/002', got %q", gNum2)
	}
}

func TestIntegration_ConcurrentNextByCode(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.concurrent.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "Concurrent Test Sequence",
		Code:            code,
		Prefix:          "CONC/",
		Padding:         5,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          true,
	}

	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	}()

	numGoroutines := 10
	numbersPerGoroutine := 10
	totalNumbers := numGoroutines * numbersPerGoroutine

	var wg sync.WaitGroup
	generatedNumbers := make(chan string, totalNumbers)
	errors := make(chan error, totalNumbers)

	wg.Add(numGoroutines)
	for i := 0; i < numGoroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < numbersPerGoroutine; j++ {
				num, err := svc.NextByCode(ctx, code)
				if err != nil {
					errors <- err
					return
				}
				generatedNumbers <- num
			}
		}()
	}

	wg.Wait()
	close(generatedNumbers)
	close(errors)

	for err := range errors {
		t.Fatalf("Concurrent NextByCode encountered error: %v", err)
	}

	// Verify all generated numbers are unique
	seen := make(map[string]bool)
	count := 0
	for num := range generatedNumbers {
		count++
		if seen[num] {
			t.Errorf("Duplicate sequence number generated: %s", num)
		}
		seen[num] = true
	}

	if count != totalNumbers {
		t.Errorf("Generated %d numbers, expected %d", count, totalNumbers)
	}

	// Verify final state in database
	finalSeq, err := svc.GetSequence(ctx, code)
	if err != nil {
		t.Fatalf("GetSequence() error = %v", err)
	}
	expectedNext := int64(1 + totalNumbers)
	if finalSeq.NumberNext != expectedNext {
		t.Errorf("Final NumberNext = %d, want %d", finalSeq.NumberNext, expectedNext)
	}
}

func TestIntegration_ConcurrentNextByCodeForCompany(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	// Create 2 test companies
	var company1ID, company2ID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_company (name, email, active, create_date, write_date)
		VALUES ($1, 'conc_co1@example.com', TRUE, NOW(), NOW())
		RETURNING id
	`, fmt.Sprintf("Conc Co1 %d", time.Now().UnixNano())).Scan(&company1ID)
	if err != nil {
		t.Fatalf("Create company 1 error = %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM res_company WHERE id = $1", company1ID) }()

	err = pool.QueryRow(ctx, `
		INSERT INTO res_company (name, email, active, create_date, write_date)
		VALUES ($1, 'conc_co2@example.com', TRUE, NOW(), NOW())
		RETURNING id
	`, fmt.Sprintf("Conc Co2 %d", time.Now().UnixNano())).Scan(&company2ID)
	if err != nil {
		t.Fatalf("Create company 2 error = %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM res_company WHERE id = $1", company2ID) }()

	code := fmt.Sprintf("conc.company.%d", time.Now().UnixNano())

	// Global sequence (used as fallback for Company 2)
	gID, err := svc.CreateSequence(ctx, &SequenceInfo{
		Name:            "Conc Global Sequence",
		Code:            code,
		Prefix:          "G-",
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          true,
	})
	if err != nil {
		t.Fatalf("Create global sequence error = %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", gID) }()

	// Company 1 specific sequence
	cID, err := svc.CreateSequence(ctx, &SequenceInfo{
		Name:            "Conc Company 1 Sequence",
		Code:            code,
		Prefix:          "C1-",
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 1,
		OrganisationID:  &company1ID,
		Active:          true,
	})
	if err != nil {
		t.Fatalf("Create company sequence error = %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", cID) }()

	numGoroutines := 6
	iterations := 5

	var wg sync.WaitGroup
	wg.Add(numGoroutines * 2)

	fallbackResults := make(chan string, numGoroutines*iterations)
	companyResults := make(chan string, numGoroutines*iterations)

	// Goroutines requesting for company 2 (which falls back to global sequence)
	for i := 0; i < numGoroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				num, err := svc.NextByCodeForOrganisation(ctx, code, &company2ID)
				if err != nil {
					t.Errorf("Fallback NextByCodeForCompany error: %v", err)
					return
				}
				fallbackResults <- num
			}
		}()
	}

	// Goroutines requesting company 1 sequence
	for i := 0; i < numGoroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				num, err := svc.NextByCodeForOrganisation(ctx, code, &company1ID)
				if err != nil {
					t.Errorf("Company 1 NextByCodeForCompany error: %v", err)
					return
				}
				companyResults <- num
			}
		}()
	}

	wg.Wait()
	close(fallbackResults)
	close(companyResults)

	fallbackSet := make(map[string]bool)
	for n := range fallbackResults {
		if fallbackSet[n] {
			t.Errorf("Duplicate global fallback sequence: %s", n)
		}
		fallbackSet[n] = true
	}

	companySet := make(map[string]bool)
	for n := range companyResults {
		if companySet[n] {
			t.Errorf("Duplicate company 1 sequence: %s", n)
		}
		companySet[n] = true
	}

	expectedCount := numGoroutines * iterations
	if len(fallbackSet) != expectedCount {
		t.Errorf("Fallback set count = %d, want %d", len(fallbackSet), expectedCount)
	}
	if len(companySet) != expectedCount {
		t.Errorf("Company set count = %d, want %d", len(companySet), expectedCount)
	}
}

func TestIntegration_CancelledContext(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	svc := NewSequenceService(pool)

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	// NextByCode
	_, err := svc.NextByCode(cancelledCtx, "any.code")
	if err == nil {
		t.Error("Expected error on cancelled context for NextByCode")
	}

	// GetSequence
	_, err = svc.GetSequence(cancelledCtx, "any.code")
	if err == nil {
		t.Error("Expected error on cancelled context for GetSequence")
	}

	// CreateSequence
	_, err = svc.CreateSequence(cancelledCtx, &SequenceInfo{Name: "Cancel", Code: "cancel.test"})
	if err == nil {
		t.Error("Expected error on cancelled context for CreateSequence")
	}

	// UpdateSequence
	err = svc.UpdateSequence(cancelledCtx, 1, &SequenceInfo{Name: "Cancel"})
	if err == nil {
		t.Error("Expected error on cancelled context for UpdateSequence")
	}

	// ResetSequence
	err = svc.ResetSequence(cancelledCtx, "cancel.test", 1)
	if err == nil {
		t.Error("Expected error on cancelled context for ResetSequence")
	}

	// ListSequences
	_, err = svc.ListSequences(cancelledCtx)
	if err == nil {
		t.Error("Expected error on cancelled context for ListSequences")
	}

	// NextByID
	_, err = svc.NextByID(cancelledCtx, 1)
	if err == nil {
		t.Error("Expected error on cancelled context for NextByID")
	}

	// GetSequenceByID
	_, err = svc.GetSequenceByID(cancelledCtx, 1)
	if err == nil {
		t.Error("Expected error on cancelled context for GetSequenceByID")
	}

	// DeleteSequence
	err = svc.DeleteSequence(cancelledCtx, 1)
	if err == nil {
		t.Error("Expected error on cancelled context for DeleteSequence")
	}

	// ResetSequenceByID
	err = svc.ResetSequenceByID(cancelledCtx, 1, 10)
	if err == nil {
		t.Error("Expected error on cancelled context for ResetSequenceByID")
	}
}

func TestIntegration_NextByID(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.byid.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "NextByID Test",
		Code:            code,
		Prefix:          "ID/",
		Padding:         4,
		NumberNext:      10,
		NumberIncrement: 2,
		Active:          true,
	}

	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	}()

	num1, err := svc.NextByID(ctx, id)
	if err != nil {
		t.Fatalf("NextByID() error = %v", err)
	}
	if num1 != "ID/0010" {
		t.Errorf("NextByID() = %q, want %q", num1, "ID/0010")
	}

	num2, err := svc.NextByID(ctx, id)
	if err != nil {
		t.Fatalf("NextByID() error = %v", err)
	}
	if num2 != "ID/0012" {
		t.Errorf("NextByID() = %q, want %q", num2, "ID/0012")
	}

	// Inactive / non-existent sequence by ID
	_, err = svc.NextByID(ctx, 999999999)
	if err == nil {
		t.Error("Expected error for non-existent sequence ID")
	}
}

func TestIntegration_GetSequenceByID(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.getbyid.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "GetByID Test",
		Code:            code,
		Prefix:          "GID/",
		Padding:         3,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          true,
	}

	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	}()

	got, err := svc.GetSequenceByID(ctx, id)
	if err != nil {
		t.Fatalf("GetSequenceByID() error = %v", err)
	}
	if got.ID != id || got.Code != code || got.Prefix != "GID/" {
		t.Errorf("GetSequenceByID() returned %+v", got)
	}

	// Non-existent ID
	_, err = svc.GetSequenceByID(ctx, 999999999)
	if err == nil {
		t.Error("Expected error for non-existent sequence ID")
	}
}

func TestIntegration_DeleteSequence(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.del.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "Delete Test",
		Code:            code,
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          true,
	}

	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}

	err = svc.DeleteSequence(ctx, id)
	if err != nil {
		t.Fatalf("DeleteSequence() error = %v", err)
	}

	// Deleting again should fail with not found
	err = svc.DeleteSequence(ctx, id)
	if err == nil {
		t.Error("Expected error deleting already deleted sequence")
	}
}

func TestIntegration_ResetSequenceByID(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.resetid.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "ResetByID Test",
		Code:            code,
		Prefix:          "RID/",
		Padding:         4,
		NumberNext:      100,
		NumberIncrement: 1,
		Active:          true,
	}

	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	}()

	err = svc.ResetSequenceByID(ctx, id, 1)
	if err != nil {
		t.Fatalf("ResetSequenceByID() error = %v", err)
	}

	num, err := svc.NextByID(ctx, id)
	if err != nil {
		t.Fatalf("NextByID() error = %v", err)
	}
	if num != "RID/0001" {
		t.Errorf("After reset, NextByID = %q, want %q", num, "RID/0001")
	}

	// Non-existent ID
	err = svc.ResetSequenceByID(ctx, 999999999, 1)
	if err == nil {
		t.Error("Expected error resetting non-existent sequence ID")
	}
}

func TestIntegration_PackageLevelFunctions(t *testing.T) {
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()

	// Initialize global sequence service
	InitSequenceService(pool)

	code := fmt.Sprintf("pkg.test.%d", time.Now().UnixNano())
	seq := &SequenceInfo{
		Name:            "Package Helper Test",
		Code:            code,
		Prefix:          "PKG-",
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 1,
		Active:          true,
	}

	id, err := CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() helper error = %v", err)
	}
	defer func() {
		_ = DeleteSequence(ctx, id)
	}()

	gotSeq, err := GetSequence(ctx, code)
	if err != nil {
		t.Fatalf("GetSequence() helper error = %v", err)
	}
	if gotSeq.ID != id {
		t.Errorf("GetSequence() helper returned ID %d, want %d", gotSeq.ID, id)
	}

	gotByID, err := GetSequenceByID(ctx, id)
	if err != nil {
		t.Fatalf("GetSequenceByID() helper error = %v", err)
	}
	if gotByID.Code != code {
		t.Errorf("GetSequenceByID() helper returned Code %s, want %s", gotByID.Code, code)
	}

	num, err := NextByCode(ctx, code)
	if err != nil {
		t.Fatalf("NextByCode() helper error = %v", err)
	}
	if num != "PKG-0001" {
		t.Errorf("NextByCode() helper returned %q, want %q", num, "PKG-0001")
	}

	numComp, err := NextByCodeForOrganisation(ctx, code, nil)
	if err != nil {
		t.Fatalf("NextByCodeForCompany() helper error = %v", err)
	}
	if numComp != "PKG-0002" {
		t.Errorf("NextByCodeForCompany() helper returned %q, want %q", numComp, "PKG-0002")
	}

	numID, err := NextByID(ctx, id)
	if err != nil {
		t.Fatalf("NextByID() helper error = %v", err)
	}
	if numID != "PKG-0003" {
		t.Errorf("NextByID() helper returned %q, want %q", numID, "PKG-0003")
	}

	updateInfo := &SequenceInfo{
		Name:            "Updated PKG Sequence",
		Prefix:          "PKG2-",
		Padding:         5,
		NumberIncrement: 1,
		Active:          true,
	}
	err = UpdateSequence(ctx, id, updateInfo)
	if err != nil {
		t.Fatalf("UpdateSequence() helper error = %v", err)
	}

	err = ResetSequence(ctx, code, 10)
	if err != nil {
		t.Fatalf("ResetSequence() helper error = %v", err)
	}

	numAfterReset, err := NextByCode(ctx, code)
	if err != nil {
		t.Fatalf("NextByCode() after reset helper error = %v", err)
	}
	if numAfterReset != "PKG2-00010" {
		t.Errorf("NextByCode() after reset helper returned %q, want %q", numAfterReset, "PKG2-00010")
	}

	list, err := ListSequences(ctx)
	if err != nil {
		t.Fatalf("ListSequences() helper error = %v", err)
	}
	if len(list) == 0 {
		t.Error("ListSequences() helper returned empty list")
	}
}

// TestIntegration_NextByCodeDateRange pins TECH-002's date-range leg: the first
// call has to create the current-year subsequence before consuming a number
// from it, and later calls must draw from (and advance) that subsequence rather
// than the parent ir.sequence row.
func TestIntegration_NextByCodeDateRange(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.daterange.%d", time.Now().UnixNano())
	year := time.Now().UTC().Format("2006")
	seq := &SequenceInfo{
		Name:            "Date Range Test",
		Code:            code,
		Prefix:          "ZQ7/%(range_year)s/",
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 2,
		UseDateRange:    true,
		Active:          true,
	}
	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	}()

	// First call: no range covers today yet, so it is created and consumed.
	num1, err := svc.NextByCode(ctx, code)
	if err != nil {
		t.Fatalf("NextByCode() first date-range call error = %v", err)
	}
	if want := "ZQ7/" + year + "/0001"; num1 != want {
		t.Errorf("first date-range number = %q, want %q", num1, want)
	}

	// Second call must read the range's own counter (3 after the step of 2),
	// not the parent sequence row's (still 1).
	num2, err := svc.NextByCode(ctx, code)
	if err != nil {
		t.Fatalf("NextByCode() second date-range call error = %v", err)
	}
	if want := "ZQ7/" + year + "/0003"; num2 != want {
		t.Errorf("second date-range number = %q, want %q", num2, want)
	}

	var seqNext int64
	if err := pool.QueryRow(ctx, "SELECT number_next FROM ir_sequence WHERE id = $1", id).Scan(&seqNext); err != nil {
		t.Fatalf("read sequence number_next: %v", err)
	}
	if seqNext != 1 {
		t.Errorf("sequence number_next = %d, want 1 (the date range owns the counter)", seqNext)
	}

	var rangeCount int
	var rangeFrom, rangeTo time.Time
	var rangeNext int64
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*), MIN(date_from), MAX(date_to), COALESCE(MAX(number_next), 0)
		FROM ir_sequence_date_range WHERE sequence_id = $1`, id,
	).Scan(&rangeCount, &rangeFrom, &rangeTo, &rangeNext); err != nil {
		t.Fatalf("read date range: %v", err)
	}
	if rangeCount != 1 {
		t.Errorf("date range rows = %d, want 1", rangeCount)
	}
	if want := fmt.Sprintf("%04d-01-01", time.Now().UTC().Year()); rangeFrom.Format("2006-01-02") != want {
		t.Errorf("date range from = %s, want %s", rangeFrom.Format("2006-01-02"), want)
	}
	if want := fmt.Sprintf("%04d-12-31", time.Now().UTC().Year()); rangeTo.Format("2006-01-02") != want {
		t.Errorf("date range to = %s, want %s", rangeTo.Format("2006-01-02"), want)
	}
	if rangeNext != 5 {
		t.Errorf("date range number_next = %d, want 5", rangeNext)
	}
}

// TestIntegration_NextByIDDateRange covers the next_by_id entry point for a
// date-range sequence. year/month come from today while range_* come from the
// owning range's date_from (Jan 1 of the current year), which is the same split
// Odoo 18 makes in ir_sequence._get_prefix_suffix.
func TestIntegration_NextByIDDateRange(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.byid.daterange.%d", time.Now().UnixNano())
	now := time.Now().UTC()
	seq := &SequenceInfo{
		Name:            "NextByID Date Range Test",
		Code:            code,
		Prefix:          "ZQ7/%(year)s%(month)s/%(range_year)s-%(range_month)s-",
		Suffix:          "-%(day)s",
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 2,
		UseDateRange:    true,
		Active:          true,
	}
	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	}()

	num1, err := svc.NextByID(ctx, id)
	if err != nil {
		t.Fatalf("NextByID() first date-range call error = %v", err)
	}
	want := fmt.Sprintf("ZQ7/%s/%s-01-0001-%s", now.Format("200601"), now.Format("2006"), now.Format("02"))
	if num1 != want {
		t.Errorf("NextByID() first date-range number = %q, want %q", num1, want)
	}

	num2, err := svc.NextByID(ctx, id)
	if err != nil {
		t.Fatalf("NextByID() second date-range call error = %v", err)
	}
	want = fmt.Sprintf("ZQ7/%s/%s-01-0003-%s", now.Format("200601"), now.Format("2006"), now.Format("02"))
	if num2 != want {
		t.Errorf("NextByID() second date-range number = %q, want %q", num2, want)
	}
}

// TestIntegration_NextByCodeDateRangeExistingSubsequence uses an explicit
// Jan 1 - Dec 31 range with a non-default starting counter to pin that godo
// reads the range's number_next and its date_from for range_* interpolation.
func TestIntegration_NextByCodeDateRangeExistingSubsequence(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.daterange.existing.%d", time.Now().UnixNano())
	now := time.Now().UTC()
	seq := &SequenceInfo{
		Name:            "Date Range Existing Test",
		Code:            code,
		Prefix:          "ZQ7/%(range_year)s/%(range_month)s-%(month)s/",
		Padding:         4,
		NumberNext:      1,
		NumberIncrement: 2,
		UseDateRange:    true,
		Active:          true,
	}
	id, err := svc.CreateSequence(ctx, seq)
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	}()

	from := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(now.Year(), time.December, 31, 0, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `
		INSERT INTO ir_sequence_date_range (sequence_id, date_from, date_to, number_next)
		VALUES ($1, $2, $3, 42)`, id, from, to); err != nil {
		t.Fatalf("insert explicit date range: %v", err)
	}

	num1, err := svc.NextByCode(ctx, code)
	if err != nil {
		t.Fatalf("NextByCode() explicit range error = %v", err)
	}
	want := fmt.Sprintf("ZQ7/%s/01-%s/0042", now.Format("2006"), now.Format("01"))
	if num1 != want {
		t.Errorf("explicit-range number = %q, want %q", num1, want)
	}

	num2, err := svc.NextByCode(ctx, code)
	if err != nil {
		t.Fatalf("NextByCode() explicit range second call error = %v", err)
	}
	want = fmt.Sprintf("ZQ7/%s/01-%s/0044", now.Format("2006"), now.Format("01"))
	if num2 != want {
		t.Errorf("explicit-range second number = %q, want %q", num2, want)
	}

	var rangeCount int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM ir_sequence_date_range WHERE sequence_id = $1", id).Scan(&rangeCount); err != nil {
		t.Fatalf("count date ranges: %v", err)
	}
	if rangeCount != 1 {
		t.Errorf("date range rows = %d, want 1 (the existing range must be reused)", rangeCount)
	}
}

// TestIntegration_NextByCodeUnknownIsTyped pins the error the RPC layer maps to
// Odoo's False: an unknown code must surface as *SequenceNotFoundError so
// ir.sequence.next_by_code can answer false instead of raising.
func TestIntegration_NextByCodeUnknownIsTyped(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.unknown.%d", time.Now().UnixNano())
	_, err := svc.NextByCode(ctx, code)
	if err == nil {
		t.Fatalf("NextByCode(%q) = nil error, want SequenceNotFoundError", code)
	}
	var notFound *SequenceNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("NextByCode(%q) error = %T (%v), want *SequenceNotFoundError", code, err, err)
	}
	if notFound.Code != code {
		t.Errorf("SequenceNotFoundError.Code = %q, want %q", notFound.Code, code)
	}
}

// TestIntegration_ConcurrentNextByCodeStandardConsecutive pins TECH-002's
// standard contention leg: N concurrent next_by_code calls on one standard
// sequence must return N distinct, consecutive numbers with no gap and no
// duplicate. Odoo's standard implementation draws from a PostgreSQL sequence,
// so concurrent callers never block on the ir_sequence row and every nextval
// yields a fresh value. godo serialises standard draws behind the process
// mutex, which preserves the same observable contract.
func TestIntegration_ConcurrentNextByCodeStandardConsecutive(t *testing.T) {
	t.Parallel()
	pool := getTestPool(t)
	if pool == nil {
		return
	}
	ctx := context.Background()
	svc := NewSequenceService(pool)

	code := fmt.Sprintf("test.standard.concurrent.%d", time.Now().UnixNano())
	id, err := svc.CreateSequence(ctx, &SequenceInfo{
		Name:            "Standard Concurrent Consecutive",
		Code:            code,
		Padding:         0,
		NumberNext:      1,
		NumberIncrement: 1,
		Implementation:  "standard",
		Active:          true,
	})
	if err != nil {
		t.Fatalf("CreateSequence() error = %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	}()

	// The implementation column must round-trip through the service so an
	// internal caller can actually request a no_gap sequence.
	stored, err := svc.GetSequence(ctx, code)
	if err != nil {
		t.Fatalf("GetSequence() error = %v", err)
	}
	if stored.Implementation != "standard" {
		t.Fatalf("stored implementation = %q, want standard", stored.Implementation)
	}

	const callers = 40
	var wg sync.WaitGroup
	numbers := make(chan string, callers)
	errs := make(chan error, callers)

	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			defer wg.Done()
			num, err := svc.NextByCode(ctx, code)
			if err != nil {
				errs <- err
				return
			}
			numbers <- num
		}()
	}
	wg.Wait()
	close(numbers)
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent NextByCode error = %v", err)
	}

	seen := make(map[int]bool, callers)
	for num := range numbers {
		value, err := strconv.Atoi(num)
		if err != nil {
			t.Fatalf("NextByCode returned non-numeric %q: %v", num, err)
		}
		if seen[value] {
			t.Errorf("duplicate sequence number %d", value)
		}
		seen[value] = true
	}
	for want := 1; want <= callers; want++ {
		if !seen[want] {
			t.Errorf("missing sequence number %d; got %d distinct values", want, len(seen))
		}
	}
}
