package config

import (
	"os"
	"testing"
)

func TestLoad(t *testing.T) {
	// Reset global config for testing
	globalConfig = nil

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}

	// Check defaults
	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("expected server host '0.0.0.0', got '%s'", cfg.Server.Host)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("expected server port 8080, got %d", cfg.Server.Port)
	}
	if cfg.Database.Port != 5432 {
		t.Errorf("expected database port 5432, got %d", cfg.Database.Port)
	}
	if cfg.Database.SSLMode != "disable" {
		t.Errorf("expected sslmode 'disable', got '%s'", cfg.Database.SSLMode)
	}
	if cfg.Logging.Level != "info" {
		t.Errorf("expected log level 'info', got '%s'", cfg.Logging.Level)
	}
}

func TestLoadWithEnvOverrides(t *testing.T) {
	// Reset global config for testing
	globalConfig = nil

	// Set environment variables
	os.Setenv("SERVER_HOST", "127.0.0.1")
	os.Setenv("SERVER_PORT", "9090")
	os.Setenv("DB_HOST", "testdb")
	os.Setenv("DB_PORT", "5433")
	os.Setenv("LOG_LEVEL", "debug")
	os.Setenv("DB_LOG_QUERIES", "true")
	defer func() {
		os.Unsetenv("SERVER_HOST")
		os.Unsetenv("SERVER_PORT")
		os.Unsetenv("DB_HOST")
		os.Unsetenv("DB_PORT")
		os.Unsetenv("LOG_LEVEL")
		os.Unsetenv("DB_LOG_QUERIES")
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}

	if cfg.Server.Host != "127.0.0.1" {
		t.Errorf("expected server host '127.0.0.1', got '%s'", cfg.Server.Host)
	}
	if cfg.Server.Port != 9090 {
		t.Errorf("expected server port 9090, got %d", cfg.Server.Port)
	}
	if cfg.Database.Host != "testdb" {
		t.Errorf("expected database host 'testdb', got '%s'", cfg.Database.Host)
	}
	if cfg.Database.Port != 5433 {
		t.Errorf("expected database port 5433, got %d", cfg.Database.Port)
	}
	if cfg.Logging.Level != "debug" {
		t.Errorf("expected log level 'debug', got '%s'", cfg.Logging.Level)
	}
	if !cfg.Database.LogQueries {
		t.Error("expected LogQueries to be true")
	}
}

func TestGetPanicsWhenNotLoaded(t *testing.T) {
	// Reset global config
	globalConfig = nil

	defer func() {
		if r := recover(); r == nil {
			t.Error("expected Get() to panic when config not loaded")
		}
	}()

	Get()
}

func TestGetReturnsConfig(t *testing.T) {
	// Reset global config
	globalConfig = nil

	// Load config first
	_, err := Load()
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}

	cfg := Get()
	if cfg == nil {
		t.Error("expected Get() to return config")
	}
}

func TestGetOrNilReturnsNilWhenNotLoaded(t *testing.T) {
	// Reset global config
	globalConfig = nil

	cfg := GetOrNil()
	if cfg != nil {
		t.Error("expected GetOrNil() to return nil when config not loaded")
	}
}

func TestGetOrNilReturnsConfig(t *testing.T) {
	// Reset global config
	globalConfig = nil

	// Load config first
	_, err := Load()
	if err != nil {
		t.Fatalf("unexpected error loading config: %v", err)
	}

	cfg := GetOrNil()
	if cfg == nil {
		t.Error("expected GetOrNil() to return config")
	}
}

func TestGetEnvString(t *testing.T) {
	tests := []struct {
		name         string
		envKey       string
		envValue     string
		defaultValue string
		expected     string
	}{
		{"env set", "TEST_STRING", "from_env", "default", "from_env"},
		{"env empty", "TEST_STRING_EMPTY", "", "default", "default"},
		{"env not set", "TEST_STRING_NOTSET", "", "default", "default"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envValue != "" {
				os.Setenv(tt.envKey, tt.envValue)
				defer os.Unsetenv(tt.envKey)
			}

			result := getEnvString(tt.envKey, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestGetEnvInt(t *testing.T) {
	tests := []struct {
		name         string
		envKey       string
		envValue     string
		defaultValue int
		expected     int
	}{
		{"env set valid", "TEST_INT", "42", 0, 42},
		{"env set invalid", "TEST_INT_INVALID", "not_a_number", 10, 10},
		{"env empty", "TEST_INT_EMPTY", "", 5, 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envValue != "" {
				os.Setenv(tt.envKey, tt.envValue)
				defer os.Unsetenv(tt.envKey)
			}

			result := getEnvInt(tt.envKey, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}
}

func TestGetEnvBool(t *testing.T) {
	tests := []struct {
		name         string
		envKey       string
		envValue     string
		defaultValue bool
		expected     bool
	}{
		{"env true", "TEST_BOOL", "true", false, true},
		{"env false", "TEST_BOOL_FALSE", "false", true, false},
		{"env 1", "TEST_BOOL_ONE", "1", false, true},
		{"env 0", "TEST_BOOL_ZERO", "0", true, false},
		{"env invalid", "TEST_BOOL_INVALID", "not_a_bool", true, true},
		{"env empty", "TEST_BOOL_EMPTY", "", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envValue != "" {
				os.Setenv(tt.envKey, tt.envValue)
				defer os.Unsetenv(tt.envKey)
			}

			result := getEnvBool(tt.envKey, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestDatabaseConfigDefaults(t *testing.T) {
	globalConfig = nil

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Database.MaxConnections != 25 {
		t.Errorf("expected max_connections 25, got %d", cfg.Database.MaxConnections)
	}
	if cfg.Database.MaxIdleConns != 5 {
		t.Errorf("expected max_idle_conns 5, got %d", cfg.Database.MaxIdleConns)
	}
}

func TestSecurityConfigDefaults(t *testing.T) {
	globalConfig = nil

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Security.PasswordCost != 10 {
		t.Errorf("expected password_cost 10, got %d", cfg.Security.PasswordCost)
	}
	if !cfg.Security.EnableCORS {
		t.Error("expected enable_cors to be true by default")
	}
}

func TestRedisConfigDefaults(t *testing.T) {
	globalConfig = nil

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Redis.Host != "localhost" {
		t.Errorf("expected redis host 'localhost', got '%s'", cfg.Redis.Host)
	}
	if cfg.Redis.Port != 6379 {
		t.Errorf("expected redis port 6379, got %d", cfg.Redis.Port)
	}
	if cfg.Redis.DB != 0 {
		t.Errorf("expected redis db 0, got %d", cfg.Redis.DB)
	}
}

func TestLoggingConfigRequestBodyFlags(t *testing.T) {
	globalConfig = nil

	// Test with flags enabled
	os.Setenv("LOG_REQUEST_BODY", "true")
	os.Setenv("LOG_RESPONSE_BODY", "true")
	defer func() {
		os.Unsetenv("LOG_REQUEST_BODY")
		os.Unsetenv("LOG_RESPONSE_BODY")
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !cfg.Logging.LogRequestBody {
		t.Error("expected LogRequestBody to be true")
	}
	if !cfg.Logging.LogResponseBody {
		t.Error("expected LogResponseBody to be true")
	}
}

// clearModeAndSecretEnv removes every environment variable that selects
// development mode or supplies a secret, so a test starts from a production
// configuration with nothing set.
func clearModeAndSecretEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"DEVELOPMENT", "GO_ENV", "GODO_DEV", "GODO_TEST", "JWT_SECRET", "SECRET_KEY"} {
		t.Setenv(k, "")
	}
}

// THREAT: an operator starts production without setting a secret and the
// server runs with a guessable key. Validate must return an error outside
// development mode for an unset or default secret.
func TestConfigRefusesDefaultSecretOutsideDevelopment(t *testing.T) {
	const strong = "0123456789abcdef0123456789abcdef-strong"
	tests := []struct {
		name      string
		env       map[string]string
		secretKey string
		dev       bool
		wantErr   bool
	}{
		{name: "unset secret, production", wantErr: true},
		{name: "config default, production", secretKey: "change-me-in-production", wantErr: true},
		{name: "legacy jwt constant, production", secretKey: "change-me-in-production-secret-key", wantErr: true},
		{name: "whitespace secret, production", secretKey: "   ", wantErr: true},
		{name: "JWT_SECRET default overrides strong SECRET_KEY", env: map[string]string{"JWT_SECRET": "change-me-in-production"}, secretKey: strong, wantErr: true},
		{name: "GO_ENV=production forces dev off", env: map[string]string{"GO_ENV": "production"}, dev: true, wantErr: true},
		{name: "strong SECRET_KEY, production", secretKey: strong, wantErr: false},
		{name: "strong JWT_SECRET, SECRET_KEY unset, production", env: map[string]string{"JWT_SECRET": strong}, wantErr: false},
		{name: "unset secret, development", dev: true, wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearModeAndSecretEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			c := &Config{Security: SecurityConfig{SecretKey: tt.secretKey, Development: tt.dev}}
			err := c.Validate()
			if tt.wantErr && err == nil {
				t.Fatal("Validate accepted an unset or default secret outside development mode")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("Validate rejected a valid configuration: %v", err)
			}
		})
	}

	// End to end through Load: a production environment with nothing set must
	// not validate (the shipped default must not count as a secret).
	t.Run("Load with no secret, production", func(t *testing.T) {
		clearModeAndSecretEnv(t)
		globalConfig = nil
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Security.Development {
			t.Fatal("test environment unexpectedly selected development mode")
		}
		if err := cfg.Validate(); err == nil {
			t.Fatalf("Validate accepted the loaded default secret %q", cfg.Security.SecretKey)
		}
	})
}
