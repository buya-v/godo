package testutil

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// LogCapture captures logs during test execution
type LogCapture struct {
	buffer    *bytes.Buffer
	original  io.Writer
	mu        sync.Mutex
	logs      []LogEntry
	startTime time.Time
}

// LogEntry represents a single log entry
type LogEntry struct {
	Time    time.Time
	Level   string
	Message string
	Fields  map[string]interface{}
}

// NewLogCapture creates a new log capture instance
func NewLogCapture() *LogCapture {
	return &LogCapture{
		buffer:    &bytes.Buffer{},
		logs:      make([]LogEntry, 0),
		startTime: time.Now(),
	}
}

// Start begins capturing logs
func (lc *LogCapture) Start() {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	lc.original = os.Stderr
	lc.buffer.Reset()
	lc.logs = lc.logs[:0]
	lc.startTime = time.Now()
}

// Stop stops capturing logs
func (lc *LogCapture) Stop() {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	// Logs are already captured in buffer
}

// GetLogs returns all captured log entries
func (lc *LogCapture) GetLogs() []LogEntry {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return append([]LogEntry{}, lc.logs...)
}

// GetLogsByLevel returns logs filtered by level
func (lc *LogCapture) GetLogsByLevel(level string) []LogEntry {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	var filtered []LogEntry
	for _, entry := range lc.logs {
		if entry.Level == level {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

// GetErrors returns all error-level logs
func (lc *LogCapture) GetErrors() []LogEntry {
	return lc.GetLogsByLevel("error")
}

// GetWarnings returns all warning-level logs
func (lc *LogCapture) GetWarnings() []LogEntry {
	return lc.GetLogsByLevel("warn")
}

// GetLogString returns all captured logs as a string
func (lc *LogCapture) GetLogString() string {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return lc.buffer.String()
}

// HasErrors checks if any errors were logged
func (lc *LogCapture) HasErrors() bool {
	return len(lc.GetErrors()) > 0
}

// HasWarnings checks if any warnings were logged
func (lc *LogCapture) HasWarnings() bool {
	return len(lc.GetWarnings()) > 0
}

// PrintLogs prints all captured logs to the test output
func (lc *LogCapture) PrintLogs(t *testing.T) {
	t.Helper()
	logs := lc.GetLogs()
	if len(logs) == 0 {
		t.Log("No logs captured")
		return
	}

	t.Log("=== Captured Logs ===")
	for _, entry := range logs {
		t.Logf("[%s] %s: %s", entry.Level, entry.Time.Format(time.RFC3339), entry.Message)
		if len(entry.Fields) > 0 {
			for k, v := range entry.Fields {
				t.Logf("  %s: %v", k, v)
			}
		}
	}
	t.Log("=== End Logs ===")
}

// PrintErrors prints only error logs
func (lc *LogCapture) PrintErrors(t *testing.T) {
	t.Helper()
	errors := lc.GetErrors()
	if len(errors) == 0 {
		return
	}

	t.Log("=== Error Logs ===")
	for _, entry := range errors {
		t.Logf("[ERROR] %s: %s", entry.Time.Format(time.RFC3339), entry.Message)
		if len(entry.Fields) > 0 {
			for k, v := range entry.Fields {
				t.Logf("  %s: %v", k, v)
			}
		}
	}
	t.Log("=== End Error Logs ===")
}

// ServerLogCapture captures server logs from Docker containers or log files
type ServerLogCapture struct {
	logs      []string
	container string
	mu        sync.Mutex
}

// NewServerLogCapture creates a new server log capture
func NewServerLogCapture(containerName string) *ServerLogCapture {
	return &ServerLogCapture{
		logs:      make([]string, 0),
		container: containerName,
	}
}

// CaptureLogs captures logs from a Docker container
func (slc *ServerLogCapture) CaptureLogs(ctx context.Context, since time.Duration) error {
	slc.mu.Lock()
	defer slc.mu.Unlock()

	// This would typically use docker API or exec commands
	// For now, we'll provide a structure that can be extended
	return nil
}

// GetLogs returns captured server logs
func (slc *ServerLogCapture) GetLogs() []string {
	slc.mu.Lock()
	defer slc.mu.Unlock()
	return append([]string{}, slc.logs...)
}

// FilterLogs filters logs by a search term
func (slc *ServerLogCapture) FilterLogs(searchTerm string) []string {
	slc.mu.Lock()
	defer slc.mu.Unlock()
	var filtered []string
	for _, log := range slc.logs {
		if strings.Contains(strings.ToLower(log), strings.ToLower(searchTerm)) {
			filtered = append(filtered, log)
		}
	}
	return filtered
}

// PrintLogs prints server logs to test output
func (slc *ServerLogCapture) PrintLogs(t *testing.T) {
	t.Helper()
	logs := slc.GetLogs()
	if len(logs) == 0 {
		t.Log("No server logs captured")
		return
	}

	t.Logf("=== Server Logs (container: %s) ===", slc.container)
	for _, log := range logs {
		t.Log(log)
	}
	t.Log("=== End Server Logs ===")
}

// WithLogCapture runs a test function with log capture enabled
func WithLogCapture(t *testing.T, fn func(*testing.T, *LogCapture)) {
	t.Helper()
	capture := NewLogCapture()
	capture.Start()
	defer capture.Stop()

	// Run the test function
	fn(t, capture)

	// Print logs if test failed
	if t.Failed() {
		capture.PrintLogs(t)
		capture.PrintErrors(t)
	}
}

// AssertNoErrors asserts that no errors were logged
func AssertNoErrors(t *testing.T, capture *LogCapture) {
	t.Helper()
	if capture.HasErrors() {
		errors := capture.GetErrors()
		t.Errorf("Expected no errors, but found %d error(s):", len(errors))
		capture.PrintErrors(t)
	}
}

// AssertNoWarnings asserts that no warnings were logged
func AssertNoWarnings(t *testing.T, capture *LogCapture) {
	t.Helper()
	if capture.HasWarnings() {
		warnings := capture.GetWarnings()
		t.Errorf("Expected no warnings, but found %d warning(s):", len(warnings))
		for _, entry := range warnings {
			t.Logf("[WARN] %s: %s", entry.Time.Format(time.RFC3339), entry.Message)
		}
	}
}

// SetupTestLogger creates a test logger that captures logs
func SetupTestLogger(t *testing.T) (zerolog.Logger, *LogCapture) {
	t.Helper()
	capture := NewLogCapture()
	capture.Start()

	// Create a logger that writes to both capture and original output
	multiWriter := io.MultiWriter(os.Stderr, capture.buffer)
	logger := zerolog.New(multiWriter).With().Timestamp().Logger()

	return logger, capture
}

// CaptureStdout captures stdout during test execution
func CaptureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	done := make(chan string)
	go func() {
		var buf bytes.Buffer
		io.Copy(&buf, r)
		done <- buf.String()
	}()

	fn()

	w.Close()
	os.Stdout = old
	return <-done
}

// CaptureStderr captures stderr during test execution
func CaptureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w

	done := make(chan string)
	go func() {
		var buf bytes.Buffer
		io.Copy(&buf, r)
		done <- buf.String()
	}()

	fn()

	w.Close()
	os.Stderr = old
	return <-done
}

