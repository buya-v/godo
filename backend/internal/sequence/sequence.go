package sequence

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/buya-v/godo/internal/db"

	"github.com/rs/zerolog/log"
)

// SequenceService provides access to number sequences
type SequenceService struct {
	dbPool *db.Pool
	mu     sync.Mutex
}

// SequenceInfo holds sequence configuration
type SequenceInfo struct {
	ID              int64
	Name            string
	Code            string
	Prefix          string
	Suffix          string
	Padding         int
	NumberNext      int64
	NumberIncrement int
	CompanyID       *int64
	UseDateRange    bool
	Active          bool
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
			return "", fmt.Errorf("sequence %s not found", code)
		}
		return "", fmt.Errorf("failed to get sequence %s: %w", code, err)
	}
	seq.CompanyID = compID

	// Generate the formatted number
	number := s.formatNumber(seq, time.Now())

	// Increment the counter
	_, err = tx.Exec(
		"UPDATE ir_sequence SET number_next = number_next + $1, updated_at = NOW() WHERE id = $2",
		seq.NumberIncrement, seq.ID,
	)
	if err != nil {
		return "", fmt.Errorf("failed to increment sequence %s: %w", code, err)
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

// formatNumber formats the sequence number with prefix, suffix, and padding
func (s *SequenceService) formatNumber(seq SequenceInfo, date time.Time) string {
	// Build the number with padding
	numStr := fmt.Sprintf("%0*d", seq.Padding, seq.NumberNext)

	// Apply prefix with date substitution
	prefix := s.substituteDatePatterns(seq.Prefix, date)

	// Apply suffix with date substitution
	suffix := s.substituteDatePatterns(seq.Suffix, date)

	return prefix + numStr + suffix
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
// %(min)s - minute
// %(sec)s - second
func (s *SequenceService) substituteDatePatterns(text string, date time.Time) string {
	replacements := map[string]string{
		"%(year)s":  date.Format("2006"),
		"%(y)s":     date.Format("06"),
		"%(month)s": date.Format("01"),
		"%(day)s":   date.Format("02"),
		"%(doy)s":   fmt.Sprintf("%03d", date.YearDay()),
		"%(woy)s":   fmt.Sprintf("%02d", s.weekOfYear(date)),
		"%(h24)s":   date.Format("15"),
		"%(min)s":   date.Format("04"),
		"%(sec)s":   date.Format("05"),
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

// CreateSequence creates a new sequence
func (s *SequenceService) CreateSequence(ctx context.Context, seq *SequenceInfo) (int64, error) {
	var id int64
	err := s.dbPool.QueryRow(ctx, `
		INSERT INTO ir_sequence (name, code, prefix, suffix, padding, number_next, number_increment, company_id, use_date_range, active, created_at, updated_at)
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
		    number_increment = $5, use_date_range = $6, active = $7, updated_at = NOW()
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

// ResetSequence resets a sequence to a specific number
func (s *SequenceService) ResetSequence(ctx context.Context, code string, numberNext int64) error {
	result, err := s.dbPool.Exec(ctx,
		"UPDATE ir_sequence SET number_next = $1, updated_at = NOW() WHERE code = $2",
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

// InitSequenceService initializes the global sequence service
func InitSequenceService(dbPool *db.Pool) {
	globalSequenceService = NewSequenceService(dbPool)
}

// GetSequenceService returns the global sequence service
func GetSequenceService() *SequenceService {
	if globalSequenceService == nil {
		panic("sequence service not initialized, call InitSequenceService() first")
	}
	return globalSequenceService
}

// GetSequenceServiceOrNil returns the global sequence service or nil if not initialized
func GetSequenceServiceOrNil() *SequenceService {
	return globalSequenceService
}
