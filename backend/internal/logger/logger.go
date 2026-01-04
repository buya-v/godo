package logger

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

var globalLogger zerolog.Logger

// Init initializes the global logger.
// Returns an error if the log file cannot be opened.
func Init(level string, format string, output string) error {
	// Set log level
	logLevel, err := zerolog.ParseLevel(level)
	if err != nil {
		logLevel = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(logLevel)

	// Set time format
	zerolog.TimeFieldFormat = time.RFC3339

	// Configure output
	var writer io.Writer
	if output == "stdout" || output == "" {
		if format == "console" {
			writer = zerolog.ConsoleWriter{
				Out:        os.Stdout,
				TimeFormat: time.RFC3339,
			}
		} else {
			writer = os.Stdout
		}
	} else {
		file, err := os.OpenFile(output, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			return fmt.Errorf("failed to open log file %s: %w", output, err)
		}
		if format == "console" {
			writer = zerolog.ConsoleWriter{
				Out:        file,
				TimeFormat: time.RFC3339,
			}
		} else {
			writer = file
		}
	}

	globalLogger = zerolog.New(writer).With().
		Timestamp().
		Caller().
		Logger()

	log.Logger = globalLogger
	return nil
}

// Get returns the global logger
func Get() zerolog.Logger {
	return globalLogger
}

// Debug logs a debug message
func Debug(msg string) {
	globalLogger.Debug().Msg(msg)
}

// Info logs an info message
func Info(msg string) {
	globalLogger.Info().Msg(msg)
}

// Warn logs a warning message
func Warn(msg string) {
	globalLogger.Warn().Msg(msg)
}

// Error logs an error message
func Error(msg string) {
	globalLogger.Error().Msg(msg)
}

// Fatal logs a fatal message and exits
func Fatal(msg string) {
	globalLogger.Fatal().Msg(msg)
}

// WithError adds an error to the log context
func WithError(err error) *zerolog.Event {
	return globalLogger.Error().Err(err)
}

// WithField adds a field to the log context
func WithField(key string, value interface{}) *zerolog.Event {
	return globalLogger.Info().Interface(key, value)
}

// WithFields adds multiple fields to the log context
func WithFields(fields map[string]interface{}) *zerolog.Event {
	event := globalLogger.Info()
	for k, v := range fields {
		event = event.Interface(k, v)
	}
	return event
}

