package report

import (
	"strings"
	"testing"
	"time"
)

func TestTemplateFuncs(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}
	funcs := engine.templateFuncs()

	t.Run("formatDate", func(t *testing.T) {
		fn := funcs["formatDate"].(func(time.Time) string)
		date := time.Date(2026, 3, 15, 14, 30, 0, 0, time.UTC)
		result := fn(date)
		if result != "2026-03-15" {
			t.Errorf("formatDate() = %q, want %q", result, "2026-03-15")
		}
	})

	t.Run("formatDateTime", func(t *testing.T) {
		fn := funcs["formatDateTime"].(func(time.Time) string)
		date := time.Date(2026, 3, 15, 14, 30, 45, 0, time.UTC)
		result := fn(date)
		if result != "2026-03-15 14:30:45" {
			t.Errorf("formatDateTime() = %q, want %q", result, "2026-03-15 14:30:45")
		}
	})

	t.Run("formatNumber", func(t *testing.T) {
		fn := funcs["formatNumber"].(func(interface{}) string)
		tests := []struct {
			input    interface{}
			expected string
		}{
			{42, "42"},
			{3.14, "3.14"},
			{"hello", "hello"},
		}
		for _, tt := range tests {
			result := fn(tt.input)
			if result != tt.expected {
				t.Errorf("formatNumber(%v) = %q, want %q", tt.input, result, tt.expected)
			}
		}
	})

	t.Run("upper", func(t *testing.T) {
		fn := funcs["upper"].(func(string) string)
		if fn("hello") != "HELLO" {
			t.Error("upper failed")
		}
	})

	t.Run("lower", func(t *testing.T) {
		fn := funcs["lower"].(func(string) string)
		if fn("HELLO") != "hello" {
			t.Error("lower failed")
		}
	})

	t.Run("title", func(t *testing.T) {
		fn := funcs["title"].(func(string) string)
		result := fn("hello world")
		if result != "Hello World" {
			t.Errorf("title() = %q, want %q", result, "Hello World")
		}
	})
}

func TestGenerateCSV(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	t.Run("basic CSV generation", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Test Report",
			ReportName: "test_report",
		}
		records := []map[string]interface{}{
			{"name": "Alice", "age": 30},
			{"name": "Bob", "age": 25},
		}

		result, err := engine.generateCSV(report, records)
		if err != nil {
			t.Fatalf("generateCSV() error = %v", err)
		}
		if result.ContentType != "text/csv; charset=utf-8" {
			t.Errorf("ContentType = %q, want %q", result.ContentType, "text/csv; charset=utf-8")
		}
		if result.Filename != "test_report.csv" {
			t.Errorf("Filename = %q, want %q", result.Filename, "test_report.csv")
		}
		content := string(result.Content)
		if !strings.Contains(content, "Alice") || !strings.Contains(content, "Bob") {
			t.Error("CSV should contain record data")
		}
	})

	t.Run("empty records returns error", func(t *testing.T) {
		report := &ReportAction{Name: "Test"}
		_, err := engine.generateCSV(report, []map[string]interface{}{})
		if err == nil {
			t.Error("Expected error for empty records")
		}
	})

	t.Run("filename from Name when ReportName is empty", func(t *testing.T) {
		report := &ReportAction{Name: "Sales Report"}
		records := []map[string]interface{}{{"id": 1}}
		result, err := engine.generateCSV(report, records)
		if err != nil {
			t.Fatal(err)
		}
		if result.Filename != "Sales_Report.csv" {
			t.Errorf("Filename = %q, want %q", result.Filename, "Sales_Report.csv")
		}
	})
}

func TestGenerateHTML(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	t.Run("with default template", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Partners",
			ReportName: "partners",
		}
		records := []map[string]interface{}{
			{"name": "Test Partner", "email": "test@example.com"},
		}

		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("generateHTML() error = %v", err)
		}
		if result.ContentType != "text/html; charset=utf-8" {
			t.Errorf("ContentType = %q", result.ContentType)
		}
		if result.Filename != "partners.html" {
			t.Errorf("Filename = %q, want %q", result.Filename, "partners.html")
		}
		content := string(result.Content)
		if !strings.Contains(content, "Partners") {
			t.Error("HTML should contain report name")
		}
		if !strings.Contains(content, "Test Partner") {
			t.Error("HTML should contain record data")
		}
	})

	t.Run("with custom template", func(t *testing.T) {
		report := &ReportAction{
			Name:     "Custom",
			Template: `<h1>{{.report.Name}}</h1><p>Count: {{.count}}</p>`,
		}
		records := []map[string]interface{}{{"id": 1}, {"id": 2}}

		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatal(err)
		}
		content := string(result.Content)
		if !strings.Contains(content, "<h1>Custom</h1>") {
			t.Errorf("Expected custom template output, got: %s", content)
		}
		if !strings.Contains(content, "Count: 2") {
			t.Errorf("Expected count=2, got: %s", content)
		}
	})
}

func TestGenerateText(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		Name:       "Text Report",
		ReportName: "text_report",
	}
	records := []map[string]interface{}{
		{"name": "Item 1", "value": 100},
	}

	result, err := engine.generateText(report, records)
	if err != nil {
		t.Fatalf("generateText() error = %v", err)
	}
	if result.ContentType != "text/plain; charset=utf-8" {
		t.Errorf("ContentType = %q", result.ContentType)
	}
	if result.Filename != "text_report.txt" {
		t.Errorf("Filename = %q, want %q", result.Filename, "text_report.txt")
	}
	content := string(result.Content)
	if !strings.Contains(content, "Text Report") {
		t.Error("Text should contain report name")
	}
}

func TestDefaultTemplates(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}
	report := &ReportAction{Name: "Test"}

	htmlTmpl := engine.defaultHTMLTemplate(report)
	if !strings.Contains(htmlTmpl, "<!DOCTYPE html>") {
		t.Error("HTML template should contain DOCTYPE")
	}
	if !strings.Contains(htmlTmpl, "{{.report.Name}}") {
		t.Error("HTML template should reference report name")
	}

	textTmpl := engine.defaultTextTemplate(report)
	if !strings.Contains(textTmpl, "{{.report.Name}}") {
		t.Error("Text template should reference report name")
	}
	if !strings.Contains(textTmpl, "{{.count}}") {
		t.Error("Text template should reference count")
	}
}

func TestNewReportEngine(t *testing.T) {
	t.Parallel()
	engine := NewReportEngine(nil, nil)
	if engine == nil {
		t.Fatal("NewReportEngine should return non-nil")
	}
}

func TestGetReportEngineOrNil(t *testing.T) {
	old := globalEngine
	defer func() { globalEngine = old }()

	globalEngine = nil
	if e := GetReportEngineOrNil(); e != nil {
		t.Error("Expected nil when not initialized")
	}

	globalEngine = &ReportEngine{}
	if e := GetReportEngineOrNil(); e == nil {
		t.Error("Expected non-nil when initialized")
	}
}

func TestGenerateHTML_InvalidTemplate(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		Name:     "Bad Template",
		Template: `{{.invalid_syntax`,
	}
	records := []map[string]interface{}{{"id": 1}}

	_, err := engine.generateHTML(report, records)
	if err == nil {
		t.Error("Expected error for invalid template")
	}
}

func TestGenerateHTML_FilenameFromName(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		Name:     "My Report",
		Template: `<p>{{.count}}</p>`,
	}
	records := []map[string]interface{}{{"id": 1}}

	result, err := engine.generateHTML(report, records)
	if err != nil {
		t.Fatal(err)
	}
	if result.Filename != "My_Report.html" {
		t.Errorf("Filename = %q, want 'My_Report.html'", result.Filename)
	}
}

func TestGenerateText_CustomTemplate(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		Name:       "Custom Text",
		ReportName: "custom",
		Template:   `Records: {{.count}}`,
	}
	records := []map[string]interface{}{{"id": 1}, {"id": 2}}

	result, err := engine.generateText(report, records)
	if err != nil {
		t.Fatal(err)
	}
	content := string(result.Content)
	if !strings.Contains(content, "Records: 2") {
		t.Errorf("Expected 'Records: 2', got: %s", content)
	}
	if result.Filename != "custom.txt" {
		t.Errorf("Filename = %q, want 'custom.txt'", result.Filename)
	}
}

func TestGenerateText_InvalidTemplate(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		Name:     "Bad",
		Template: `{{.invalid`,
	}
	records := []map[string]interface{}{{"id": 1}}

	_, err := engine.generateText(report, records)
	if err == nil {
		t.Error("Expected error for invalid template")
	}
}

func TestGenerateText_FilenameFromName(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		Name: "Sales Summary",
	}
	records := []map[string]interface{}{{"id": 1}}

	result, err := engine.generateText(report, records)
	if err != nil {
		t.Fatal(err)
	}
	if result.Filename != "Sales_Summary.txt" {
		t.Errorf("Filename = %q, want 'Sales_Summary.txt'", result.Filename)
	}
}

func TestGenerateCSV_FilenameWithExtension(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		ReportName: "data.csv",
	}
	records := []map[string]interface{}{{"id": 1}}

	result, err := engine.generateCSV(report, records)
	if err != nil {
		t.Fatal(err)
	}
	// Should not double-append .csv
	if result.Filename != "data.csv" {
		t.Errorf("Filename = %q, want 'data.csv'", result.Filename)
	}
}

func TestInitReportEngine(t *testing.T) {
	old := globalEngine
	defer func() { globalEngine = old }()

	e := InitReportEngine(nil, nil)
	if e == nil {
		t.Fatal("InitReportEngine should return non-nil")
	}
	if globalEngine != e {
		t.Error("Expected globalEngine to be set")
	}
}

func TestGetReportEngine_Panic(t *testing.T) {
	old := globalEngine
	defer func() { globalEngine = old }()

	globalEngine = nil
	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected panic when globalEngine is nil")
		}
	}()
	GetReportEngine()
}

func TestGenerateCSV_MultipleFields(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		Name:       "Multi Field Report",
		ReportName: "multi",
	}
	records := []map[string]interface{}{
		{"id": 1, "name": "Alice", "email": "alice@test.com", "active": true},
		{"id": 2, "name": "Bob", "email": "bob@test.com", "active": false},
	}

	result, err := engine.generateCSV(report, records)
	if err != nil {
		t.Fatal(err)
	}
	content := string(result.Content)
	// Verify all records present
	if !strings.Contains(content, "Alice") || !strings.Contains(content, "Bob") {
		t.Error("CSV should contain all record data")
	}
	if !strings.Contains(content, "alice@test.com") {
		t.Error("CSV should contain email data")
	}
}

func TestGenerateHTML_WithExistingExtension(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		Name:       "Report",
		ReportName: "report.html",
		Template:   `<p>{{.count}}</p>`,
	}
	records := []map[string]interface{}{{"id": 1}}

	result, err := engine.generateHTML(report, records)
	if err != nil {
		t.Fatal(err)
	}
	// Should not double-append .html
	if result.Filename != "report.html" {
		t.Errorf("Filename = %q, want 'report.html'", result.Filename)
	}
}

func TestGenerateText_WithExistingExtension(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		Name:       "Report",
		ReportName: "report.txt",
	}
	records := []map[string]interface{}{{"id": 1}}

	result, err := engine.generateText(report, records)
	if err != nil {
		t.Fatal(err)
	}
	if result.Filename != "report.txt" {
		t.Errorf("Filename = %q, want 'report.txt'", result.Filename)
	}
}

func TestGenerateHTML_TemplateExecutionError(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	// Template that calls a function that will error during execution
	report := &ReportAction{
		Name:     "Bad Exec",
		Template: `{{template "nonexistent" .}}`,
	}
	records := []map[string]interface{}{{"id": 1}}

	_, err := engine.generateHTML(report, records)
	if err == nil {
		t.Error("Expected error for template execution error")
	}
}

func TestGenerateCSV_SingleRecord(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	report := &ReportAction{
		Name: "Single",
	}
	records := []map[string]interface{}{
		{"id": 1, "name": "Only One"},
	}

	result, err := engine.generateCSV(report, records)
	if err != nil {
		t.Fatal(err)
	}
	content := string(result.Content)
	if !strings.Contains(content, "Only One") {
		t.Error("CSV should contain the single record")
	}
	if result.Filename != "Single.csv" {
		t.Errorf("Filename = %q, want 'Single.csv'", result.Filename)
	}
}
