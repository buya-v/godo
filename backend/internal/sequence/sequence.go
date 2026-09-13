package sequence

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"

	"github.com/rs/zerolog/log"
)

// SequenceService provides access to number sequences
type SequenceService struct {
	dbPool *db.Pool
	mu     sync.Mutex
}

// SequenceInfo holds sequence configuration
type SequenceInfo struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Code            string `json:"code"`
	Prefix          string `json:"prefix"`
	Suffix          string `json:"suffix"`
	Padding         int    `json:"padding"`
	NumberNext      int64  `json:"number_next"`
	NumberIncrement int    `json:"number_increment"`
	CompanyID       *int64 `json:"company_id,omitempty"`
	UseDateRange    bool   `json:"use_date_range"`
	Active          bool   `json:"active"`
}

// SequenceNotFoundError reports that no active sequence matched a code. Odoo's
// ir.sequence.next_by_code returns False in that case rather than raising, so
// the RPC layer checks for this type and answers with a JSON false.
type SequenceNotFoundError struct {
	Code string
}

func (e *SequenceNotFoundError) Error() string {
	return fmt.Sprintf("sequence %s not found", e.Code)
}

// NewSequenceService creates a new sequence service
func NewSequenceService(dbPool *db.Pool) *SequenceService {
	return &SequenceService{
		dbPool: dbPool,
	}
}

// NextByCode gets the next number for a sequence code and increments the counter
// Thread-safe: uses database-level locking
func (s *SequenceService) NextByCode(ctx context.Context, code string) (string, error) {
	return s.NextByCodeForCompany(ctx, code, nil)
}

// NextByCodeForCompany gets the next number for a sequence code and specific company
func (s *SequenceService) NextByCodeForCompany(ctx context.Context, code string, companyID *int64) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Use transaction with row locking for thread safety
	tx, err := s.dbPool.BeginTx(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to start transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Query sequence with FOR UPDATE to lock the row
	var seq SequenceInfo
	var query string
	var args []interface{}

	if companyID != nil {
		query = `
			SELECT id, name, code, COALESCE(prefix, ''), COALESCE(suffix, ''),
			       COALESCE(padding, 5), number_next, COALESCE(number_increment, 1),
			       company_id, COALESCE(use_date_range, FALSE)
			FROM ir_sequence
			WHERE code = $1 AND (company_id = $2 OR company_id IS NULL) AND active = TRUE
			ORDER BY company_id DESC NULLS LAST
			LIMIT 1
			FOR UPDATE
		`
		args = []interface{}{code, *companyID}
	} else {
		query = `
			SELECT id, name, code, COALESCE(prefix, ''), COALESCE(suffix, ''),
			       COALESCE(padding, 5), number_next, COALESCE(number_increment, 1),
			       company_id, COALESCE(use_date_range, FALSE)
			FROM ir_sequence
			WHERE code = $1 AND active = TRUE
			ORDER BY company_id DESC NULLS LAST
			LIMIT 1
			FOR UPDATE
		`
		args = []interface{}{code}
	}

	var compID *int64
	err = tx.QueryRow(query, args...).Scan(
		&seq.ID, &seq.Name, &seq.Code, &seq.Prefix, &seq.Suffix,
		&seq.Padding, &seq.NumberNext, &seq.NumberIncrement,
		&compID, &seq.UseDateRange,
	)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return "", &SequenceNotFoundError{Code: code}
		}
		return "", fmt.Errorf("failed to get sequence %s: %w", code, err)
	}
	seq.CompanyID = compID

	number, err := s.consumeNext(tx, seq, sequenceNow(ctx))
	if err != nil {
		return "", err
	}

	// Commit transaction
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("failed to commit transaction: %w", err)
	}

	log.Debug().
		Str("code", code).
		Str("number", number).
		Int64("next", seq.NumberNext+int64(seq.NumberIncrement)).
		Msg("Sequence number generated")

	return number, nil
}

// NextByID gets the next number for a sequence by ID and increments the counter
// Thread-safe: uses database-level locking
func (s *SequenceService) NextByID(ctx context.Context, id int64) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.dbPool.BeginTx(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to start transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var seq SequenceInfo
	var compID *int64

	err = tx.QueryRow(`
		SELECT id, name, code, COALESCE(prefix, ''), COALESCE(suffix, ''),
		       COALESCE(padding, 5), number_next, COALESCE(number_increment, 1),
		       company_id, COALESCE(use_date_range, FALSE)
		FROM ir_sequence
		WHERE id = $1 AND active = TRUE
		FOR UPDATE
	`, id).Scan(
		&seq.ID, &seq.Name, &seq.Code, &seq.Prefix, &seq.Suffix,
		&seq.Padding, &seq.NumberNext, &seq.NumberIncrement,
		&compID, &seq.UseDateRange,
	)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return "", fmt.Errorf("sequence with id %d not found or inactive", id)
		}
		return "", fmt.Errorf("failed to get sequence %d: %w", id, err)
	}
	seq.CompanyID = compID

	number, err := s.consumeNext(tx, seq, sequenceNow(ctx))
	if err != nil {
		return "", err
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("failed to commit transaction: %w", err)
	}

	log.Debug().
		Int64("id", id).
		Str("code", seq.Code).
		Str("number", number).
		Int64("next", seq.NumberNext+int64(seq.NumberIncrement)).
		Msg("Sequence number generated by ID")

	return number, nil
}

// sequenceNow is the moment a sequence number is drawn for, in the time zone
// the reference would use: the caller's context tz when the ORM environment
// carries one, UTC otherwise (ir.sequence._get_prefix_suffix reads
// self._context.get('tz') or 'UTC'). The server's local clock is never used,
// so the date patterns do not depend on where godo runs.
func sequenceNow(ctx context.Context) time.Time {
	now := time.Now().UTC()
	if e, ok := env.FromContext(ctx); ok && e != nil {
		if tz := e.Tz(); tz != "" {
			if loc, err := time.LoadLocation(tz); err == nil {
				return now.In(loc)
			}
		}
	}
	return now
}

// consumeNext formats the next value for seq inside tx and advances whichever
// counter owns it: the date-range row when the sequence uses date ranges, the
// sequence row itself otherwise. It mirrors Odoo 18's
// ir_sequence._next / _next_do split.
func (s *SequenceService) consumeNext(tx *db.Transaction, seq SequenceInfo, at time.Time) (string, error) {
	if seq.UseDateRange {
		rng, err := s.resolveDateRange(tx, seq.ID, at)
		if err != nil {
			return "", fmt.Errorf("sequence %s: %w", seq.Code, err)
		}
		// Odoo's date-range path reads the counter from the date-range row, not
		// from the parent sequence row (ir.sequence._next dispatches to
		// ir.sequence.date_range._next).
		rangeSeq := seq
		rangeSeq.NumberNext = rng.NumberNext
		number := s.formatNumberWithRange(rangeSeq, at, rng.DateFrom)
		if _, err := tx.Exec(
			"UPDATE ir_sequence_date_range SET number_next = number_next + $1, write_date = NOW() WHERE id = $2",
			seq.NumberIncrement, rng.ID,
		); err != nil {
			return "", fmt.Errorf("failed to increment date range for sequence %s: %w", seq.Code, err)
		}
		return number, nil
	}

	number := s.formatNumber(seq, at)
	if _, err := tx.Exec(
		"UPDATE ir_sequence SET number_next = number_next + $1, write_date = NOW() WHERE id = $2",
		seq.NumberIncrement, seq.ID,
	); err != nil {
		return "", fmt.Errorf("failed to increment sequence %s: %w", seq.Code, err)
	}
	return number, nil
}

// dateRangeRow is the per-period counter that owns a date-range sequence's
// numbers.
type dateRangeRow struct {
	ID         int64
	DateFrom   time.Time
	DateTo     time.Time
	NumberNext int64
}

// resolveDateRange returns the date-range row covering at, creating one that
// spans the reference's default period (Jan 1 to Dec 31 of at's year) when none
// exists. Existing adjacent ranges clip the new period so it never overlaps
// them, matching Odoo 18 ir_sequence._get_and_create_date_range.
func (s *SequenceService) resolveDateRange(tx *db.Transaction, seqID int64, at time.Time) (*dateRangeRow, error) {
	row, err := s.lockCoveringDateRange(tx, seqID, at)
	if err != nil {
		return nil, err
	}
	if row != nil {
		return row, nil
	}

	from := time.Date(at.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(at.Year(), time.December, 31, 0, 0, 0, 0, time.UTC)

	// A later range starting inside this period clips its end.
	var nextFrom time.Time
	err = tx.QueryRow(`
		SELECT date_from FROM ir_sequence_date_range
		WHERE sequence_id = $1 AND date_from >= $2 AND date_from <= $3
		ORDER BY date_from DESC LIMIT 1
	`, seqID, from, to).Scan(&nextFrom)
	if err == nil {
		to = nextFrom.AddDate(0, 0, -1)
	} else if err.Error() != "no rows in result set" {
		return nil, fmt.Errorf("failed to inspect later date ranges: %w", err)
	}

	// A previous range ending inside this period clips its start.
	var prevTo time.Time
	err = tx.QueryRow(`
		SELECT date_to FROM ir_sequence_date_range
		WHERE sequence_id = $1 AND date_to >= $2 AND date_to <= $3
		ORDER BY date_to DESC LIMIT 1
	`, seqID, from, to).Scan(&prevTo)
	if err == nil {
		from = prevTo.AddDate(0, 0, 1)
	} else if err.Error() != "no rows in result set" {
		return nil, fmt.Errorf("failed to inspect earlier date ranges: %w", err)
	}

	var id int64
	err = tx.QueryRow(`
		INSERT INTO ir_sequence_date_range (sequence_id, date_from, date_to, number_next)
		VALUES ($1, $2, $3, 1)
		ON CONFLICT (sequence_id, date_from, date_to) DO NOTHING
		RETURNING id
	`, seqID, from, to).Scan(&id)
	if err != nil {
		if err.Error() != "no rows in result set" {
			return nil, fmt.Errorf("failed to create date range: %w", err)
		}
		// Another writer inserted the covering range first; use it.
		return s.lockCoveringDateRange(tx, seqID, at)
	}

	return &dateRangeRow{ID: id, DateFrom: from, DateTo: to, NumberNext: 1}, nil
}

// lockCoveringDateRange takes a row lock on the range that contains at, or
// returns nil when none does.
func (s *SequenceService) lockCoveringDateRange(tx *db.Transaction, seqID int64, at time.Time) (*dateRangeRow, error) {
	row := &dateRangeRow{}
	err := tx.QueryRow(`
		SELECT id, date_from, date_to, number_next
		FROM ir_sequence_date_range
		WHERE sequence_id = $1 AND date_from <= $2 AND date_to >= $2
		ORDER BY date_from DESC
		LIMIT 1
		FOR UPDATE
	`, seqID, at).Scan(&row.ID, &row.DateFrom, &row.DateTo, &row.NumberNext)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to lock date range: %w", err)
	}
	return row, nil
}

// formatNumber formats the sequence number with prefix, suffix, and padding
func (s *SequenceService) formatNumber(seq SequenceInfo, date time.Time) string {
	padding := seq.Padding
	if padding < 0 {
		padding = 0
	}
	// Build the number with padding
	numStr := fmt.Sprintf("%0*d", padding, seq.NumberNext)

	// Apply prefix with date substitution
	prefix := s.substituteDatePatterns(seq.Prefix, date)

	// Apply suffix with date substitution
	suffix := s.substituteDatePatterns(seq.Suffix, date)

	return prefix + numStr + suffix
}

// formatNumberWithRange formats a number for a date-range sequence. The date
// patterns year/month/day come from date (today by default) while range_*
// patterns come from rangeDate, the date_from of the owning range. Odoo makes
// the same distinction in ir_sequence._get_prefix_suffix.
func (s *SequenceService) formatNumberWithRange(seq SequenceInfo, date, rangeDate time.Time) string {
	padding := seq.Padding
	if padding < 0 {
		padding = 0
	}
	numStr := fmt.Sprintf("%0*d", padding, seq.NumberNext)

	prefix := s.substituteDatePatternsRange(seq.Prefix, date, rangeDate)
	suffix := s.substituteDatePatternsRange(seq.Suffix, date, rangeDate)

	return prefix + numStr + suffix
}

// substituteDatePatternsRange is substituteDatePatterns with the range_*
// patterns sourced from rangeDate rather than date.
func (s *SequenceService) substituteDatePatternsRange(text string, date, rangeDate time.Time) string {
	replacements := map[string]string{
		"%(year)s":        date.Format("2006"),
		"%(y)s":           date.Format("06"),
		"%(month)s":       date.Format("01"),
		"%(day)s":         date.Format("02"),
		"%(doy)s":         fmt.Sprintf("%03d", date.YearDay()),
		"%(woy)s":         fmt.Sprintf("%02d", s.weekOfYear(date)),
		"%(h24)s":         date.Format("15"),
		"%(h12)s":         date.Format("03"),
		"%(min)s":         date.Format("04"),
		"%(sec)s":         date.Format("05"),
		"%(range_year)s":  rangeDate.Format("2006"),
		"%(range_month)s": rangeDate.Format("01"),
	}

	result := text
	for pattern, value := range replacements {
		result = strings.ReplaceAll(result, pattern, value)
	}
	return result
}

// substituteDatePatterns replaces date patterns in prefix/suffix
// Supported patterns:
// %(year)s - 4-digit year
// %(y)s - 2-digit year
// %(month)s - 2-digit month
// %(day)s - 2-digit day
// %(doy)s - day of year (3 digits)
// %(woy)s - week of year (2 digits)
// %(h24)s - hour (24h format)
// %(h12)s - hour (12h format)
// %(min)s - minute
// %(sec)s - second
// %(range_year)s - 4-digit range year
// %(range_month)s - 2-digit range month
func (s *SequenceService) substituteDatePatterns(text string, date time.Time) string {
	replacements := map[string]string{
		"%(year)s":        date.Format("2006"),
		"%(y)s":           date.Format("06"),
		"%(month)s":       date.Format("01"),
		"%(day)s":         date.Format("02"),
		"%(doy)s":         fmt.Sprintf("%03d", date.YearDay()),
		"%(woy)s":         fmt.Sprintf("%02d", s.weekOfYear(date)),
		"%(h24)s":         date.Format("15"),
		"%(h12)s":         date.Format("03"),
		"%(min)s":         date.Format("04"),
		"%(sec)s":         date.Format("05"),
		"%(range_year)s":  date.Format("2006"),
		"%(range_month)s": date.Format("01"),
	}

	result := text
	for pattern, value := range replacements {
		result = strings.ReplaceAll(result, pattern, value)
	}
	return result
}

// weekOfYear returns the ISO week number
func (s *SequenceService) weekOfYear(date time.Time) int {
	_, week := date.ISOWeek()
	return week
}

// GetSequence retrieves sequence info by code
func (s *SequenceService) GetSequence(ctx context.Context, code string) (*SequenceInfo, error) {
	var seq SequenceInfo
	var compID *int64

	err := s.dbPool.QueryRow(ctx, `
		SELECT id, name, code, COALESCE(prefix, ''), COALESCE(suffix, ''),
		       COALESCE(padding, 5), number_next, COALESCE(number_increment, 1),
		       company_id, COALESCE(use_date_range, FALSE), active
		FROM ir_sequence
		WHERE code = $1
		ORDER BY company_id DESC NULLS LAST
		LIMIT 1
	`, code).Scan(
		&seq.ID, &seq.Name, &seq.Code, &seq.Prefix, &seq.Suffix,
		&seq.Padding, &seq.NumberNext, &seq.NumberIncrement,
		&compID, &seq.UseDateRange, &seq.Active,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("sequence %s not found", code)
		}
		return nil, fmt.Errorf("failed to get sequence %s: %w", code, err)
	}
	seq.CompanyID = compID

	return &seq, nil
}

// GetSequenceByID retrieves sequence info by ID
func (s *SequenceService) GetSequenceByID(ctx context.Context, id int64) (*SequenceInfo, error) {
	var seq SequenceInfo
	var compID *int64

	err := s.dbPool.QueryRow(ctx, `
		SELECT id, name, code, COALESCE(prefix, ''), COALESCE(suffix, ''),
		       COALESCE(padding, 5), number_next, COALESCE(number_increment, 1),
		       company_id, COALESCE(use_date_range, FALSE), active
		FROM ir_sequence
		WHERE id = $1
	`, id).Scan(
		&seq.ID, &seq.Name, &seq.Code, &seq.Prefix, &seq.Suffix,
		&seq.Padding, &seq.NumberNext, &seq.NumberIncrement,
		&compID, &seq.UseDateRange, &seq.Active,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("sequence with id %d not found", id)
		}
		return nil, fmt.Errorf("failed to get sequence %d: %w", id, err)
	}
	seq.CompanyID = compID

	return &seq, nil
}

// CreateSequence creates a new sequence
func (s *SequenceService) CreateSequence(ctx context.Context, seq *SequenceInfo) (int64, error) {
	var id int64
	err := s.dbPool.QueryRow(ctx, `
		INSERT INTO ir_sequence (name, code, prefix, suffix, padding, number_next, number_increment, company_id, use_date_range, active, create_date, write_date)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW(), NOW())
		RETURNING id
	`, seq.Name, seq.Code, seq.Prefix, seq.Suffix, seq.Padding, seq.NumberNext, seq.NumberIncrement, seq.CompanyID, seq.UseDateRange, seq.Active,
	).Scan(&id)

	if err != nil {
		return 0, fmt.Errorf("failed to create sequence: %w", err)
	}

	log.Info().
		Str("code", seq.Code).
		Int64("id", id).
		Msg("Sequence created")

	return id, nil
}

// UpdateSequence updates an existing sequence
func (s *SequenceService) UpdateSequence(ctx context.Context, id int64, seq *SequenceInfo) error {
	result, err := s.dbPool.Exec(ctx, `
		UPDATE ir_sequence
		SET name = $1, prefix = $2, suffix = $3, padding = $4,
		    number_increment = $5, use_date_range = $6, active = $7, write_date = NOW()
		WHERE id = $8
	`, seq.Name, seq.Prefix, seq.Suffix, seq.Padding, seq.NumberIncrement, seq.UseDateRange, seq.Active, id)

	if err != nil {
		return fmt.Errorf("failed to update sequence: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("sequence with id %d not found", id)
	}

	return nil
}

// DeleteSequence deletes a sequence by ID
func (s *SequenceService) DeleteSequence(ctx context.Context, id int64) error {
	result, err := s.dbPool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("failed to delete sequence %d: %w", id, err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("sequence with id %d not found", id)
	}
	return nil
}

// ResetSequence resets a sequence to a specific number
func (s *SequenceService) ResetSequence(ctx context.Context, code string, numberNext int64) error {
	result, err := s.dbPool.Exec(ctx,
		"UPDATE ir_sequence SET number_next = $1, write_date = NOW() WHERE code = $2",
		numberNext, code,
	)

	if err != nil {
		return fmt.Errorf("failed to reset sequence %s: %w", code, err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("sequence %s not found", code)
	}

	log.Info().
		Str("code", code).
		Int64("number_next", numberNext).
		Msg("Sequence reset")

	return nil
}

// ResetSequenceByID resets a sequence to a specific number by ID
func (s *SequenceService) ResetSequenceByID(ctx context.Context, id int64, numberNext int64) error {
	result, err := s.dbPool.Exec(ctx,
		"UPDATE ir_sequence SET number_next = $1, write_date = NOW() WHERE id = $2",
		numberNext, id,
	)

	if err != nil {
		return fmt.Errorf("failed to reset sequence %d: %w", id, err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("sequence with id %d not found", id)
	}

	log.Info().
		Int64("id", id).
		Int64("number_next", numberNext).
		Msg("Sequence reset by ID")

	return nil
}

// ListSequences returns all sequences
func (s *SequenceService) ListSequences(ctx context.Context) ([]SequenceInfo, error) {
	rows, err := s.dbPool.Query(ctx, `
		SELECT id, name, code, COALESCE(prefix, ''), COALESCE(suffix, ''),
		       COALESCE(padding, 5), number_next, COALESCE(number_increment, 1),
		       company_id, COALESCE(use_date_range, FALSE), active
		FROM ir_sequence
		ORDER BY code
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to list sequences: %w", err)
	}
	defer rows.Close()

	var sequences []SequenceInfo
	for rows.Next() {
		var seq SequenceInfo
		var compID *int64
		if err := rows.Scan(
			&seq.ID, &seq.Name, &seq.Code, &seq.Prefix, &seq.Suffix,
			&seq.Padding, &seq.NumberNext, &seq.NumberIncrement,
			&compID, &seq.UseDateRange, &seq.Active,
		); err != nil {
			return nil, fmt.Errorf("failed to scan sequence: %w", err)
		}
		seq.CompanyID = compID
		sequences = append(sequences, seq)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating sequences: %w", err)
	}

	return sequences, nil
}

// Global sequence service instance
var globalSequenceService *SequenceService
var globalSequenceMu sync.RWMutex

// InitSequenceService initializes the global sequence service
func InitSequenceService(dbPool *db.Pool) {
	globalSequenceMu.Lock()
	defer globalSequenceMu.Unlock()
	globalSequenceService = NewSequenceService(dbPool)
}

// GetSequenceService returns the global sequence service
func GetSequenceService() *SequenceService {
	globalSequenceMu.RLock()
	defer globalSequenceMu.RUnlock()
	if globalSequenceService == nil {
		panic("sequence service not initialized, call InitSequenceService() first")
	}
	return globalSequenceService
}

// GetSequenceServiceOrNil returns the global sequence service or nil if not initialized
func GetSequenceServiceOrNil() *SequenceService {
	globalSequenceMu.RLock()
	defer globalSequenceMu.RUnlock()
	return globalSequenceService
}

// NextByCode generates the next formatted number for a sequence code using the global service
func NextByCode(ctx context.Context, code string) (string, error) {
	return GetSequenceService().NextByCode(ctx, code)
}

// NextByCodeForCompany generates the next formatted number for a sequence code and specific company using the global service
func NextByCodeForCompany(ctx context.Context, code string, companyID *int64) (string, error) {
	return GetSequenceService().NextByCodeForCompany(ctx, code, companyID)
}

// NextByID generates the next formatted number for a sequence ID using the global service
func NextByID(ctx context.Context, id int64) (string, error) {
	return GetSequenceService().NextByID(ctx, id)
}

// GetSequence retrieves sequence info by code using the global service
func GetSequence(ctx context.Context, code string) (*SequenceInfo, error) {
	return GetSequenceService().GetSequence(ctx, code)
}

// GetSequenceByID retrieves sequence info by ID using the global service
func GetSequenceByID(ctx context.Context, id int64) (*SequenceInfo, error) {
	return GetSequenceService().GetSequenceByID(ctx, id)
}

// CreateSequence creates a new sequence using the global service
func CreateSequence(ctx context.Context, seq *SequenceInfo) (int64, error) {
	return GetSequenceService().CreateSequence(ctx, seq)
}

// UpdateSequence updates an existing sequence using the global service
func UpdateSequence(ctx context.Context, id int64, seq *SequenceInfo) error {
	return GetSequenceService().UpdateSequence(ctx, id, seq)
}

// DeleteSequence deletes a sequence by ID using the global service
func DeleteSequence(ctx context.Context, id int64) error {
	return GetSequenceService().DeleteSequence(ctx, id)
}

// ResetSequence resets a sequence by code using the global service
func ResetSequence(ctx context.Context, code string, numberNext int64) error {
	return GetSequenceService().ResetSequence(ctx, code, numberNext)
}

// ListSequences returns all sequences using the global service
func ListSequences(ctx context.Context) ([]SequenceInfo, error) {
	return GetSequenceService().ListSequences(ctx)
}
