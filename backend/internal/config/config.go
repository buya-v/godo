package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config holds all configuration for the application
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	Logging  LoggingConfig
	Security SecurityConfig
}

// ServerConfig holds server configuration
type ServerConfig struct {
	Host         string
	Port         int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

// DatabaseConfig holds database configuration
type DatabaseConfig struct {
	Host               string
	Port               int
	User               string
	Password           string
	Name               string
	SSLMode            string
	MaxConnections     int
	MaxIdleConns       int
	ConnMaxLifetime    time.Duration
	ReadReplica        *DatabaseConfig // Optional read replica
	LogQueries         bool            // Log all SQL queries (debug mode)
	SlowQueryThreshold time.Duration   // Log queries slower than this (0 = disabled)
}

// RedisConfig holds Redis configuration
type RedisConfig struct {
	Host     string
	Port     int
	Password string
	DB       int
	TTL      time.Duration
}

// LoggingConfig holds logging configuration
type LoggingConfig struct {
	Level           string
	Format          string
	Output          string
	TimeFormat      string
	LogRequestBody  bool // Log HTTP request bodies (debug mode)
	LogResponseBody bool // Log HTTP response bodies (debug mode)
}

// SecurityConfig holds security configuration
type SecurityConfig struct {
	SecretKey      string
	TokenExpiry    time.Duration
	PasswordCost   int
	EnableCORS     bool
	AllowedOrigins []string
	Development    bool // Enable development-only features (e.g. plaintext passwords)
	// FieldAccessDefaultAllow decides a field that has no ir.model.fields.access
	// row: true (the default, in every mode) allows it whenever the model ACL
	// allows the model -- rows then restrict; false denies it. Development mode
	// does not change it.
	FieldAccessDefaultAllow bool
}

var globalConfig *Config

// legacyDefaultSecrets are signing keys that have shipped in this repository
// (as a config default or a code fallback). They are public, so they are never
// accepted as a secret.
var legacyDefaultSecrets = map[string]struct{}{
	"change-me-in-production":            {},
	"change-me-in-production-secret-key": {},
}

// IsInsecureSecret reports whether s cannot be used as a signing secret: it is
// empty, only whitespace, or a default that has been published in the tree.
func IsInsecureSecret(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return true
	}
	_, known := legacyDefaultSecrets[trimmed]
	return known
}

// EffectiveSecret returns the secret the token signer will use: JWT_SECRET
// when set (it takes precedence), otherwise SECRET_KEY / security.secret_key.
func (c *Config) EffectiveSecret() string {
	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		return secret
	}
	return c.Security.SecretKey
}

// Validate checks configuration for security issues. It prints warnings for
// relaxed settings and returns an error for a configuration that must not
// start: outside development mode, an unset or default signing secret.
// Should be called after logger is initialized; callers must exit on error.
func (c *Config) Validate() error {
	// Resolve the mode first, so a forced-off development flag cannot excuse
	// a missing secret below.
	if os.Getenv("GO_ENV") == "production" && c.Security.Development {
		fmt.Fprintln(os.Stderr, "CRITICAL: Development mode is enabled while GO_ENV=production. This is a misconfiguration. Forcing development mode OFF.")
		c.Security.Development = false
	}

	if c.Security.Development {
		fmt.Fprintln(os.Stderr, "WARNING: Development mode is enabled. Plaintext passwords are accepted and security is relaxed. Do NOT use in production.")
		return nil
	}

	if IsInsecureSecret(c.EffectiveSecret()) {
		return errors.New("no signing secret configured: set SECRET_KEY (or JWT_SECRET, or security.secret_key in config.yaml) to a strong random value; unset and default values are refused outside development mode")
	}
	return nil
}

// Load loads configuration from file and environment variables
func Load() (*Config, error) {
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	viper.AddConfigPath("./config")
	viper.AddConfigPath("$HOME/.odoo")

	// Set defaults
	setDefaults()

	// Read from environment variables
	viper.SetEnvPrefix("ODOO")
	viper.AutomaticEnv()

	// Read config file
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("error reading config file: %w", err)
		}
	}

	config := &Config{
		Server: ServerConfig{
			Host:         getEnvString("SERVER_HOST", viper.GetString("server.host")),
			Port:         getEnvInt("SERVER_PORT", viper.GetInt("server.port")),
			ReadTimeout:  viper.GetDuration("server.read_timeout"),
			WriteTimeout: viper.GetDuration("server.write_timeout"),
			IdleTimeout:  viper.GetDuration("server.idle_timeout"),
		},
		Database: DatabaseConfig{
			Host:               getEnvString("DB_HOST", viper.GetString("database.host")),
			Port:               getEnvInt("DB_PORT", viper.GetInt("database.port")),
			User:               getEnvString("DB_USER", viper.GetString("database.user")),
			Password:           getEnvString("DB_PASSWORD", viper.GetString("database.password")),
			Name:               getEnvString("DB_NAME", viper.GetString("database.name")),
			SSLMode:            getEnvString("DB_SSLMODE", viper.GetString("database.sslmode")),
			MaxConnections:     viper.GetInt("database.max_connections"),
			MaxIdleConns:       viper.GetInt("database.max_idle_conns"),
			ConnMaxLifetime:    viper.GetDuration("database.conn_max_lifetime"),
			LogQueries:         getEnvBool("DB_LOG_QUERIES", viper.GetBool("database.log_queries")),
			SlowQueryThreshold: viper.GetDuration("database.slow_query_threshold"),
		},
		Redis: RedisConfig{
			Host:     getEnvString("REDIS_HOST", viper.GetString("redis.host")),
			Port:     getEnvInt("REDIS_PORT", viper.GetInt("redis.port")),
			Password: getEnvString("REDIS_PASSWORD", viper.GetString("redis.password")),
			DB:       viper.GetInt("redis.db"),
			TTL:      viper.GetDuration("redis.ttl"),
		},
		Logging: LoggingConfig{
			Level:           getEnvString("LOG_LEVEL", viper.GetString("logging.level")),
			Format:          viper.GetString("logging.format"),
			Output:          viper.GetString("logging.output"),
			TimeFormat:      viper.GetString("logging.time_format"),
			LogRequestBody:  getEnvBool("LOG_REQUEST_BODY", viper.GetBool("logging.log_request_body")),
			LogResponseBody: getEnvBool("LOG_RESPONSE_BODY", viper.GetBool("logging.log_response_body")),
		},
		Security: SecurityConfig{
			SecretKey:               getEnvString("SECRET_KEY", viper.GetString("security.secret_key")),
			TokenExpiry:             viper.GetDuration("security.token_expiry"),
			PasswordCost:            viper.GetInt("security.password_cost"),
			EnableCORS:              viper.GetBool("security.enable_cors"),
			AllowedOrigins:          viper.GetStringSlice("security.allowed_origins"),
			Development:             getEnvBool("DEVELOPMENT", viper.GetBool("security.development")) || os.Getenv("GO_ENV") == "development" || os.Getenv("GODO_DEV") == "1" || os.Getenv("GODO_TEST") == "1",
			FieldAccessDefaultAllow: fieldAccessDefaultAllow(),
		},
	}

	globalConfig = config
	return config, nil
}

// Get returns the global configuration
func Get() *Config {
	if globalConfig == nil {
		panic("config not loaded, call Load() first")
	}
	return globalConfig
}

// GetOrNil returns the global configuration or nil if not loaded
// This is useful for tests and optional configuration checks
func GetOrNil() *Config {
	return globalConfig
}

func setDefaults() {
	// Server defaults
	viper.SetDefault("server.host", "0.0.0.0")
	viper.SetDefault("server.port", 8080)
	viper.SetDefault("server.read_timeout", "30s")
	viper.SetDefault("server.write_timeout", "30s")
	viper.SetDefault("server.idle_timeout", "120s")

	// Database defaults
	viper.SetDefault("database.host", "localhost")
	viper.SetDefault("database.port", 5432)
	viper.SetDefault("database.user", "odoo")
	viper.SetDefault("database.password", "odoo")
	viper.SetDefault("database.name", "odoo")
	viper.SetDefault("database.sslmode", "disable")
	viper.SetDefault("database.max_connections", 25)
	viper.SetDefault("database.max_idle_conns", 5)
	viper.SetDefault("database.conn_max_lifetime", "5m")
	viper.SetDefault("database.log_queries", false)
	viper.SetDefault("database.slow_query_threshold", "100ms")

	// Redis defaults
	viper.SetDefault("redis.host", "localhost")
	viper.SetDefault("redis.port", 6379)
	viper.SetDefault("redis.password", "")
	viper.SetDefault("redis.db", 0)
	viper.SetDefault("redis.ttl", "1h")

	// Logging defaults
	viper.SetDefault("logging.level", "info")
	viper.SetDefault("logging.format", "json")
	viper.SetDefault("logging.output", "stdout")
	viper.SetDefault("logging.time_format", "2006-01-02T15:04:05Z07:00")
	viper.SetDefault("logging.log_request_body", false)
	viper.SetDefault("logging.log_response_body", false)

	// Security defaults
	// No default secret: outside development mode Validate refuses to start
	// without one, and development mode generates a random per-process key.
	viper.SetDefault("security.secret_key", "")
	viper.SetDefault("security.token_expiry", "24h")
	viper.SetDefault("security.password_cost", 10)
	viper.SetDefault("security.enable_cors", true)
	viper.SetDefault("security.allowed_origins", []string{"*"})
	viper.SetDefault("security.development", false)
	// Owner decision 2026-12-08: allow unless restricted, in every mode.
	viper.SetDefault("security.field_access_default_allow", true)
}

// fieldAccessDefaultAllow resolves security.field_access_default_allow, with
// FIELD_ACCESS_DEFAULT_ALLOW taking precedence. A value that does not parse as
// a boolean cannot be trusted to mean "allow", so it fails closed to false.
func fieldAccessDefaultAllow() bool {
	if value := os.Getenv("FIELD_ACCESS_DEFAULT_ALLOW"); value != "" {
		allow, err := strconv.ParseBool(value)
		if err != nil {
			fmt.Fprintf(os.Stderr, "WARNING: FIELD_ACCESS_DEFAULT_ALLOW=%q is not a boolean; denying fields without an ir.model.fields.access row.\n", value)
			return false
		}
		return allow
	}
	return viper.GetBool("security.field_access_default_allow")
}

func getEnvString(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolValue, err := strconv.ParseBool(value); err == nil {
			return boolValue
		}
	}
	return defaultValue
}
