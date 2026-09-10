package config

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/buya-v/godo/internal/db"

	"github.com/rs/zerolog/log"
)

// ParameterService provides access to database-backed system parameters (ir.config_parameter)
type ParameterService struct {
	dbPool *db.Pool
	cache  map[string]cachedParam
	mu     sync.RWMutex
	ttl    time.Duration
}

type cachedParam struct {
	value     string
	expiresAt time.Time
}

// NewParameterService creates a new parameter service
func NewParameterService(dbPool *db.Pool) *ParameterService {
	return &ParameterService{
		dbPool: dbPool,
		cache:  make(map[string]cachedParam),
		ttl:    5 * time.Minute, // Cache TTL
	}
}

// GetParam retrieves a parameter value by key
func (s *ParameterService) GetParam(ctx context.Context, key string) (string, error) {
	// Check cache first
	s.mu.RLock()
	if cached, ok := s.cache[key]; ok && time.Now().Before(cached.expiresAt) {
		s.mu.RUnlock()
		return cached.value, nil
	}
	s.mu.RUnlock()

	// Query database
	var value string
	err := s.dbPool.QueryRow(ctx,
		"SELECT value FROM ir_config_parameter WHERE key = $1 AND active = TRUE",
		key,
	).Scan(&value)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return "", fmt.Errorf("parameter %s not found", key)
		}
		return "", fmt.Errorf("failed to get parameter %s: %w", key, err)
	}

	// Update cache
	s.mu.Lock()
	s.cache[key] = cachedParam{
		value:     value,
		expiresAt: time.Now().Add(s.ttl),
	}
	s.mu.Unlock()

	return value, nil
}

// GetParamDefault retrieves a parameter value with a default fallback
func (s *ParameterService) GetParamDefault(ctx context.Context, key, defaultValue string) string {
	value, err := s.GetParam(ctx, key)
	if err != nil {
		return defaultValue
	}
	return value
}

// GetParamBool retrieves a parameter as boolean
func (s *ParameterService) GetParamBool(ctx context.Context, key string, defaultValue bool) bool {
	value, err := s.GetParam(ctx, key)
	if err != nil {
		return defaultValue
	}

	// Parse boolean-like strings
	switch value {
	case "true", "True", "TRUE", "1", "yes", "Yes", "YES":
		return true
	case "false", "False", "FALSE", "0", "no", "No", "NO", "":
		return false
	default:
		return defaultValue
	}
}

// GetParamInt retrieves a parameter as integer
func (s *ParameterService) GetParamInt(ctx context.Context, key string, defaultValue int) int {
	value, err := s.GetParam(ctx, key)
	if err != nil {
		return defaultValue
	}

	intVal, err := strconv.Atoi(value)
	if err != nil {
		return defaultValue
	}
	return intVal
}

// GetParamFloat retrieves a parameter as float64
func (s *ParameterService) GetParamFloat(ctx context.Context, key string, defaultValue float64) float64 {
	value, err := s.GetParam(ctx, key)
	if err != nil {
		return defaultValue
	}

	floatVal, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return defaultValue
	}
	return floatVal
}

// SetParam sets a parameter value (creates if not exists)
func (s *ParameterService) SetParam(ctx context.Context, key, value string) error {
	_, err := s.dbPool.Exec(ctx, `
		INSERT INTO ir_config_parameter (key, value, active, create_date, write_date)
		VALUES ($1, $2, TRUE, NOW(), NOW())
		ON CONFLICT (key) DO UPDATE SET
			value = EXCLUDED.value,
			write_date = NOW()
	`, key, value)

	if err != nil {
		return fmt.Errorf("failed to set parameter %s: %w", key, err)
	}

	// Update cache
	s.mu.Lock()
	s.cache[key] = cachedParam{
		value:     value,
		expiresAt: time.Now().Add(s.ttl),
	}
	s.mu.Unlock()

	log.Info().Str("key", key).Msg("System parameter updated")
	return nil
}

// DeleteParam removes a parameter
func (s *ParameterService) DeleteParam(ctx context.Context, key string) error {
	result, err := s.dbPool.Exec(ctx,
		"DELETE FROM ir_config_parameter WHERE key = $1",
		key,
	)

	if err != nil {
		return fmt.Errorf("failed to delete parameter %s: %w", key, err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("parameter %s not found", key)
	}

	// Remove from cache
	s.mu.Lock()
	delete(s.cache, key)
	s.mu.Unlock()

	log.Info().Str("key", key).Msg("System parameter deleted")
	return nil
}

// GetAllParams returns all active parameters
func (s *ParameterService) GetAllParams(ctx context.Context) (map[string]string, error) {
	rows, err := s.dbPool.Query(ctx,
		"SELECT key, value FROM ir_config_parameter WHERE active = TRUE ORDER BY key",
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get parameters: %w", err)
	}
	defer rows.Close()

	params := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("failed to scan parameter: %w", err)
		}
		params[key] = value
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating parameters: %w", err)
	}

	return params, nil
}

// ClearCache clears the parameter cache
func (s *ParameterService) ClearCache() {
	s.mu.Lock()
	s.cache = make(map[string]cachedParam)
	s.mu.Unlock()
}

// Global parameter service instance
var globalParamService *ParameterService

// InitParameterService initializes the global parameter service
func InitParameterService(dbPool *db.Pool) {
	globalParamService = NewParameterService(dbPool)
}

// GetParameterService returns the global parameter service
func GetParameterService() *ParameterService {
	if globalParamService == nil {
		panic("parameter service not initialized, call InitParameterService() first")
	}
	return globalParamService
}

// GetParameterServiceOrNil returns the global parameter service or nil if not initialized
func GetParameterServiceOrNil() *ParameterService {
	return globalParamService
}
