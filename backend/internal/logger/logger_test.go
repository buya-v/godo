package logger

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
)

func TestInit_Stdout(t *testing.T) {
	err := Init("info", "json", "stdout")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestInit_Empty(t *testing.T) {
	err := Init("info", "json", "")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestInit_Console(t *testing.T) {
	err := Init("info", "console", "stdout")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestInit_InvalidLevel(t *testing.T) {
	// Invalid level should default to info
	err := Init("invalid", "json", "stdout")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestInit_FileOutput(t *testing.T) {
	// Create a temp file for testing
	tmpDir := t.TempDir()
	logFile := filepath.Join(tmpDir, "test.log")

	err := Init("info", "json", logFile)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Verify file was created
	_, err = os.Stat(logFile)
	if os.IsNotExist(err) {
		t.Error("expected log file to be created")
	}
}

func TestInit_FileOutputConsole(t *testing.T) {
	tmpDir := t.TempDir()
	logFile := filepath.Join(tmpDir, "test_console.log")

	err := Init("info", "console", logFile)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Verify file was created
	_, err = os.Stat(logFile)
	if os.IsNotExist(err) {
		t.Error("expected log file to be created")
	}
}

func TestInit_InvalidFilePath(t *testing.T) {
	// Try to write to a directory that doesn't exist
	err := Init("info", "json", "/nonexistent/path/to/log.log")
	if err == nil {
		t.Error("expected error for invalid file path")
	}
}

func TestGet(t *testing.T) {
	Init("info", "json", "stdout")
	logger := Get()

	// Verify we get a logger
	if logger.GetLevel() == zerolog.Disabled {
		t.Error("expected enabled logger")
	}
}

func TestDebug(t *testing.T) {
	// Capture output
	var buf bytes.Buffer
	globalLogger = zerolog.New(&buf)
	zerolog.SetGlobalLevel(zerolog.DebugLevel)

	Debug("test debug message")

	// Just verify no panic
}

func TestInfo(t *testing.T) {
	var buf bytes.Buffer
	globalLogger = zerolog.New(&buf)
	zerolog.SetGlobalLevel(zerolog.InfoLevel)

	Info("test info message")

	output := buf.String()
	if output == "" {
		t.Error("expected log output")
	}
}

func TestWarn(t *testing.T) {
	var buf bytes.Buffer
	globalLogger = zerolog.New(&buf)
	zerolog.SetGlobalLevel(zerolog.WarnLevel)

	Warn("test warning message")

	output := buf.String()
	if output == "" {
		t.Error("expected log output")
	}
}

func TestError(t *testing.T) {
	var buf bytes.Buffer
	globalLogger = zerolog.New(&buf)
	zerolog.SetGlobalLevel(zerolog.ErrorLevel)

	Error("test error message")

	output := buf.String()
	if output == "" {
		t.Error("expected log output")
	}
}

func TestWithError(t *testing.T) {
	var buf bytes.Buffer
	globalLogger = zerolog.New(&buf)
	zerolog.SetGlobalLevel(zerolog.ErrorLevel)

	testErr := errors.New("test error")
	event := WithError(testErr)
	event.Msg("error occurred")

	output := buf.String()
	if output == "" {
		t.Error("expected log output")
	}
}

func TestWithField(t *testing.T) {
	var buf bytes.Buffer
	globalLogger = zerolog.New(&buf)
	zerolog.SetGlobalLevel(zerolog.InfoLevel)

	event := WithField("key", "value")
	event.Msg("log with field")

	output := buf.String()
	if output == "" {
		t.Error("expected log output")
	}
}

func TestWithFields(t *testing.T) {
	var buf bytes.Buffer
	globalLogger = zerolog.New(&buf)
	zerolog.SetGlobalLevel(zerolog.InfoLevel)

	fields := map[string]interface{}{
		"key1": "value1",
		"key2": 42,
		"key3": true,
	}
	event := WithFields(fields)
	event.Msg("log with fields")

	output := buf.String()
	if output == "" {
		t.Error("expected log output")
	}
}

func TestLogLevels(t *testing.T) {
	tests := []struct {
		level    string
		expected zerolog.Level
	}{
		{"debug", zerolog.DebugLevel},
		{"info", zerolog.InfoLevel},
		{"warn", zerolog.WarnLevel},
		{"error", zerolog.ErrorLevel},
		{"fatal", zerolog.FatalLevel},
		{"panic", zerolog.PanicLevel},
		{"trace", zerolog.TraceLevel},
	}

	for _, tt := range tests {
		t.Run(tt.level, func(t *testing.T) {
			err := Init(tt.level, "json", "stdout")
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			level := zerolog.GlobalLevel()
			if level != tt.expected {
				t.Errorf("expected level %v, got %v", tt.expected, level)
			}
		})
	}
}
