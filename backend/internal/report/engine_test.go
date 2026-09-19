package report

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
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

// ---------------------------------------------------------------------------
// PDF Reporting Engine Tests
// Comprehensive suites for PDF template parsing, context injection,
// and document generation foundations.
// ---------------------------------------------------------------------------

func TestPDFReportTemplateParsing(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	t.Run("default template contains HTML5 structure and print styles", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Executive Summary",
			ReportName: "exec_summary",
			ReportType: ReportTypePDF,
		}
		tmpl := engine.defaultHTMLTemplate(report)

		expectedElements := []string{
			"<!DOCTYPE html>",
			"<html",
			"<head>",
			`<meta charset="utf-8">`,
			"<title>{{.report.Name}}</title>",
			"<style>",
			"border-collapse: collapse;",
			"width: 100%;",
			"th { background-color: #4CAF50; color: white; }",
			"tr:nth-child(even) { background-color: #f2f2f2; }",
			".footer { margin-top: 20px; font-size: 12px; color: #666; }",
			"<h1>{{.report.Name}}</h1>",
			"Generated: {{formatDateTime .now}}",
			"Total Records: {{.count}}",
			"<table>",
			"<thead>",
			"<tbody>",
			"Generated by GODO Report Engine",
		}

		for _, elem := range expectedElements {
			if !strings.Contains(tmpl, elem) {
				t.Errorf("default HTML template missing required PDF element: %q", elem)
			}
		}

		// Execute default template to verify valid parsing and rendering
		records := []map[string]interface{}{
			{"id": 101, "partner": "Acme Corp", "total": 1500.50},
			{"id": 102, "partner": "Globex Inc", "total": 2300.00},
		}
		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("Failed to execute default HTML template for PDF: %v", err)
		}
		content := string(result.Content)
		if !strings.Contains(content, "Executive Summary") {
			t.Error("Output should contain report name")
		}
		if !strings.Contains(content, "Total Records: 2") {
			t.Error("Output should contain total records count")
		}
		if !strings.Contains(content, "Acme Corp") || !strings.Contains(content, "Globex Inc") {
			t.Error("Output should render record contents in table")
		}
	})

	t.Run("custom PDF template with print styles and page break rules", func(t *testing.T) {
		customTmpl := `<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>{{.report.Name}}</title>
    <style>
        @page {
            size: A4 portrait;
            margin: 15mm 20mm;
        }
        @media print {
            .no-print { display: none; }
            .page-break { page-break-after: always; }
        }
        body { font-family: 'Helvetica Neue', Arial, sans-serif; }
        .header { border-bottom: 2px solid #333; padding-bottom: 10px; }
        .document-title { font-size: 24px; font-weight: bold; color: #1a365d; }
        .metadata-box { margin: 15px 0; padding: 10px; background: #edf2f7; }
        .data-table { width: 100%; border-collapse: collapse; }
        .data-table th, .data-table td { padding: 8px 12px; border: 1px solid #cbd5e0; }
        .page-footer { position: fixed; bottom: 0; width: 100%; text-align: center; font-size: 9pt; }
    </style>
</head>
<body>
    <div class="header">
        <div class="document-title">{{upper .report.Name}}</div>
        <div>Date: {{formatDate .now}}</div>
    </div>
    <div class="metadata-box">
        <div>Model: {{.report.Model}} | Total Items: {{.count}}</div>
    </div>
    <table class="data-table">
        <thead>
            <tr>
                <th>Item</th>
                <th>Quantity</th>
                <th>Price</th>
            </tr>
        </thead>
        <tbody>
            {{range .records}}
            <tr>
                <td>{{.item}}</td>
                <td>{{formatNumber .qty}}</td>
                <td>${{formatNumber .price}}</td>
            </tr>
            {{end}}
        </tbody>
    </table>
    <div class="page-break"></div>
    <div class="page-footer">Page 1 - Confidential</div>
</body>
</html>`

		report := &ReportAction{
			Name:       "Inventory Stock Sheet",
			Model:      "product.product",
			ReportName: "stock_sheet",
			ReportType: ReportTypePDF,
			Template:   customTmpl,
		}

		records := []map[string]interface{}{
			{"item": "Widget A", "qty": 100, "price": 12.50},
			{"item": "Gadget B", "qty": 45, "price": 99.99},
		}

		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("Failed to parse and execute custom PDF template: %v", err)
		}

		content := string(result.Content)
		if !strings.Contains(content, "INVENTORY STOCK SHEET") {
			t.Error("Custom template should apply upper function to report name")
		}
		if !strings.Contains(content, "@page {") || !strings.Contains(content, "page-break-after: always;") {
			t.Error("Custom template should contain print CSS and page-break styling")
		}
		if !strings.Contains(content, "Widget A") || !strings.Contains(content, "Gadget B") {
			t.Error("Custom template should render all line items")
		}
		if !strings.Contains(content, "$12.5") || !strings.Contains(content, "$99.99") {
			t.Error("Custom template should format numeric values")
		}
	})

	t.Run("custom PDF template with invoice layout", func(t *testing.T) {
		invoiceTmpl := `<!DOCTYPE html>
<html>
<head><title>{{.report.Name}}</title></head>
<body>
    <div class="invoice-header">
        <h2>INVOICE</h2>
        <p>Report: {{title .report.Name}}</p>
        <p>Created: {{formatDate .now}}</p>
    </div>
    <table class="invoice-table">
        <thead>
            <tr>
                <th>Description</th>
                <th>Qty</th>
                <th>Unit Price</th>
            </tr>
        </thead>
        <tbody>
            {{range .records}}
            <tr>
                <td>{{.description}}</td>
                <td>{{formatNumber .quantity}}</td>
                <td>{{formatNumber .unit_price}}</td>
            </tr>
            {{end}}
        </tbody>
    </table>
    <div class="invoice-summary">
        <p>Total Line Items: {{.count}}</p>
    </div>
</body>
</html>`

		report := &ReportAction{
			Name:       "customer invoice",
			Model:      "account.move",
			ReportName: "invoice_001",
			ReportType: ReportTypePDF,
			Template:   invoiceTmpl,
		}

		records := []map[string]interface{}{
			{"description": "Consulting Services", "quantity": 10, "unit_price": 150.00},
			{"description": "Server Hosting", "quantity": 1, "unit_price": 500.00},
		}

		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("Failed to execute invoice PDF template: %v", err)
		}
		content := string(result.Content)
		if !strings.Contains(content, "Customer Invoice") {
			t.Errorf("Expected title-cased report name, got: %s", content)
		}
		if !strings.Contains(content, "Consulting Services") || !strings.Contains(content, "Server Hosting") {
			t.Error("Invoice line items missing from output")
		}
	})

	t.Run("template syntax errors return clear parsing failure", func(t *testing.T) {
		testCases := []struct {
			name     string
			template string
		}{
			{"unclosed action tag", `<h1>{{.report.Name</h1>`},
			{"missing if condition", `{{if}}<h1>Count</h1>{{end}}`},
			{"unclosed if block", `{{if .count}}<h1>Count</h1>`},
			{"unregistered template function", `<h1>{{customFunc .report.Name}}</h1>`},
			{"missing range pipeline", `{{range}}<div>item</div>{{end}}`},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				report := &ReportAction{
					Name:       "Test Error",
					ReportType: ReportTypePDF,
					Template:   tc.template,
				}
				records := []map[string]interface{}{{"id": 1}}

				_, err := engine.generateHTML(report, records)
				if err == nil {
					t.Errorf("Expected parse error for template %q, got nil", tc.template)
					return
				}
				if !strings.Contains(err.Error(), "failed to parse template") {
					t.Errorf("Error should mention parse failure, got: %v", err)
				}
			})
		}
	})

	t.Run("template execution errors return failure", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Exec Error Report",
			ReportType: ReportTypePDF,
			Template:   `<h1>{{template "non_existent_sub_template" .}}</h1>`,
		}
		records := []map[string]interface{}{{"id": 1}}

		_, err := engine.generateHTML(report, records)
		if err == nil {
			t.Fatal("Expected error when executing non-existent sub-template")
		}
		if !strings.Contains(err.Error(), "failed to execute template") {
			t.Errorf("Error should mention execution failure, got: %v", err)
		}
	})

	t.Run("control flow conditionals and loops in PDF templates", func(t *testing.T) {
		tmpl := `{{if eq .count 0}}
<p class="empty-state">No records available</p>
{{else}}
<ul>
{{range $index, $record := .records}}
    <li>Item #{{$index}}: {{$record.title}} (Status: {{upper $record.status}})</li>
{{end}}
</ul>
{{end}}`

		report := &ReportAction{
			Name:       "Task List",
			ReportType: ReportTypePDF,
			Template:   tmpl,
		}

		// Test branch with records
		records := []map[string]interface{}{
			{"title": "Initial Draft", "status": "draft"},
			{"title": "Review Step", "status": "pending"},
		}
		res, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("Failed to execute conditional template: %v", err)
		}
		content := string(res.Content)
		if !strings.Contains(content, "Item #0: Initial Draft (Status: DRAFT)") {
			t.Errorf("Expected indexed item with uppercase status, got: %s", content)
		}
		if !strings.Contains(content, "Item #1: Review Step (Status: PENDING)") {
			t.Errorf("Expected second item, got: %s", content)
		}
		if strings.Contains(content, "No records available") {
			t.Error("Output should not contain empty state message when records exist")
		}

		// Test branch with empty records
		emptyRes, err := engine.generateHTML(report, []map[string]interface{}{})
		if err != nil {
			t.Fatalf("Failed to execute template with empty records: %v", err)
		}
		emptyContent := string(emptyRes.Content)
		if !strings.Contains(emptyContent, "No records available") {
			t.Errorf("Expected empty state message, got: %s", emptyContent)
		}
	})
}

func TestPDFReportContextInjection(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	t.Run("report metadata injected into context", func(t *testing.T) {
		report := &ReportAction{
			ID:              42,
			Name:            "Comprehensive Audit Report",
			Model:           "res.partner",
			ReportType:      ReportTypePDF,
			ReportName:      "audit_report",
			Template:        `<div id="meta">ID:{{.report.ID}}|Name:{{.report.Name}}|Model:{{.report.Model}}|Type:{{.report.ReportType}}|ReportName:{{.report.ReportName}}|PrintName:{{.report.PrintReportName}}|Multi:{{.report.Multi}}|Attachment:{{.report.Attachment}}|BindingModel:{{.report.BindingModel}}|BindingType:{{.report.BindingType}}|Active:{{.report.Active}}</div>`,
			PrintReportName: "Print_Audit",
			Multi:           true,
			Attachment:      "audit.pdf",
			BindingModel:    "res.partner",
			BindingType:     "report",
			Active:          true,
		}

		records := []map[string]interface{}{{"id": 1, "name": "Partner A"}}
		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("generateHTML failed: %v", err)
		}

		content := string(result.Content)
		expectedStrings := []string{
			"ID:42",
			"Name:Comprehensive Audit Report",
			"Model:res.partner",
			"Type:pdf",
			"ReportName:audit_report",
			"PrintName:Print_Audit",
			"Multi:true",
			"Attachment:audit.pdf",
			"BindingModel:res.partner",
			"BindingType:report",
			"Active:true",
		}
		for _, exp := range expectedStrings {
			if !strings.Contains(content, exp) {
				t.Errorf("Context missing expected report metadata field %q in output: %s", exp, content)
			}
		}
	})

	t.Run("records slice with diverse data types injected", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Type Test Report",
			ReportType: ReportTypePDF,
			Template: `{{range .records}}
<div>
    <span>ID:{{.id}}</span>
    <span>Name:{{.name}}</span>
    <span>Active:{{.active}}</span>
    <span>Score:{{.score}}</span>
    <span>Rate:{{.rate}}</span>
    <span>NilField:{{.nil_val}}</span>
</div>
{{end}}`,
		}

		records := []map[string]interface{}{
			{
				"id":      1001,
				"name":    "Alpha Corp",
				"active":  true,
				"score":   98.75,
				"rate":    42,
				"nil_val": nil,
			},
			{
				"id":      1002,
				"name":    "Beta LLC",
				"active":  false,
				"score":   0.0,
				"rate":    -5,
				"nil_val": nil,
			},
		}

		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("generateHTML failed: %v", err)
		}

		content := string(result.Content)
		if !strings.Contains(content, "ID:1001") || !strings.Contains(content, "Name:Alpha Corp") || !strings.Contains(content, "Active:true") || !strings.Contains(content, "Score:98.75") {
			t.Errorf("First record types not correctly rendered: %s", content)
		}
		if !strings.Contains(content, "ID:1002") || !strings.Contains(content, "Name:Beta LLC") || !strings.Contains(content, "Active:false") || !strings.Contains(content, "Rate:-5") {
			t.Errorf("Second record types not correctly rendered: %s", content)
		}
	})

	t.Run("count and now variables injected accurately", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Timestamp & Count Test",
			ReportType: ReportTypePDF,
			Template:   `<p>Count:{{.count}}|Date:{{formatDate .now}}|DateTime:{{formatDateTime .now}}|Year:{{.now.Year}}</p>`,
		}

		before := time.Now()
		records := []map[string]interface{}{
			{"id": 1},
			{"id": 2},
			{"id": 3},
		}

		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("generateHTML failed: %v", err)
		}
		after := time.Now()

		content := string(result.Content)
		if !strings.Contains(content, "Count:3") {
			t.Errorf("Expected Count:3, got: %s", content)
		}

		currentDate := before.Format("2006-01-02")
		if !strings.Contains(content, fmt.Sprintf("Date:%s", currentDate)) {
			t.Errorf("Expected current date %s, got: %s", currentDate, content)
		}

		currentYear := fmt.Sprintf("Year:%d", before.Year())
		if !strings.Contains(content, currentYear) && !strings.Contains(content, fmt.Sprintf("Year:%d", after.Year())) {
			t.Errorf("Expected current year, got: %s", content)
		}
	})

	t.Run("template functions in pipeline execution", func(t *testing.T) {
		report := &ReportAction{
			Name:       "pipeline test report",
			ReportType: ReportTypePDF,
			Template: `<div>
    <p>Upper: {{.report.Name | upper}}</p>
    <p>Lower: {{"SHOUTING TEXT" | lower}}</p>
    <p>Title: {{.report.Name | title}}</p>
    {{range .records}}
    <p>Record Upper: {{.code | upper}}</p>
    <p>Record Number: {{formatNumber .amount}}</p>
    {{end}}
</div>`,
		}

		records := []map[string]interface{}{
			{"code": "inv-001-a", "amount": 1234.56},
		}

		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("generateHTML failed: %v", err)
		}

		content := string(result.Content)
		if !strings.Contains(content, "Upper: PIPELINE TEST REPORT") {
			t.Errorf("Expected uppercase in pipeline, got: %s", content)
		}
		if !strings.Contains(content, "Lower: shouting text") {
			t.Errorf("Expected lowercase in pipeline, got: %s", content)
		}
		if !strings.Contains(content, "Title: Pipeline Test Report") {
			t.Errorf("Expected title case in pipeline, got: %s", content)
		}
		if !strings.Contains(content, "Record Upper: INV-001-A") {
			t.Errorf("Expected record code uppercase, got: %s", content)
		}
		if !strings.Contains(content, "Record Number: 1234.56") {
			t.Errorf("Expected formatted number, got: %s", content)
		}
	})

	t.Run("html entity escaping in injected context prevents script injection", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Security <Test> & 'Report'",
			ReportType: ReportTypePDF,
			Template:   `<h1>{{.report.Name}}</h1><div>{{range .records}}<p>{{.malicious_input}}</p>{{end}}</div>`,
		}

		records := []map[string]interface{}{
			{"malicious_input": `<script>alert("xss")</script>&<b>bold</b>`},
		}

		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("generateHTML failed: %v", err)
		}

		content := string(result.Content)
		// Verifying HTML escaping occurred
		if strings.Contains(content, `<script>`) {
			t.Error("Malicious <script> tag was not escaped")
		}
		if !strings.Contains(content, "&lt;script&gt;alert(&#34;xss&#34;)&lt;/script&gt;") && !strings.Contains(content, "&lt;script&gt;") {
			t.Errorf("Expected properly escaped script tag, got: %s", content)
		}
		if !strings.Contains(content, "&amp;&lt;b&gt;bold&lt;/b&gt;") && !strings.Contains(content, "&lt;b&gt;bold&lt;/b&gt;") {
			t.Errorf("Expected escaped HTML entities, got: %s", content)
		}
	})

	t.Run("unicode characters in injected context", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Олон улсын тайлан (International Report)",
			ReportType: ReportTypePDF,
			Template: `<div>
    <h1>{{.report.Name}}</h1>
    {{range .records}}
    <p>{{.language}}: {{.greeting}}</p>
    {{end}}
</div>`,
		}

		records := []map[string]interface{}{
			{"language": "Mongolian", "greeting": "Сайн байна уу? Үйлчилгээний тайлан."},
			{"language": "Japanese", "greeting": "こんにちは、レポートです。"},
			{"language": "French", "greeting": "Rapport généré avec succès."},
			{"language": "Emoji", "greeting": "📊 🚀 Document Ready ✅"},
		}

		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("generateHTML failed: %v", err)
		}

		content := string(result.Content)
		if !strings.Contains(content, "Сайн байна уу? Үйлчилгээний тайлан.") {
			t.Error("Mongolian Cyrillic text not properly preserved")
		}
		if !strings.Contains(content, "こんにちは、レポートです。") {
			t.Error("Japanese text not properly preserved")
		}
		if !strings.Contains(content, "Rapport généré avec succès.") {
			t.Error("French accented text not properly preserved")
		}
		if !strings.Contains(content, "📊 🚀 Document Ready ✅") {
			t.Error("Emoji text not properly preserved")
		}
	})
}

func TestPDFDocumentGenerationFoundations(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}

	t.Run("report type constants defined", func(t *testing.T) {
		if ReportTypePDF != "pdf" {
			t.Errorf("ReportTypePDF = %q, want %q", ReportTypePDF, "pdf")
		}
		if ReportTypeHTML != "html" {
			t.Errorf("ReportTypeHTML = %q, want %q", ReportTypeHTML, "html")
		}
		if ReportTypeCSV != "csv" {
			t.Errorf("ReportTypeCSV = %q, want %q", ReportTypeCSV, "csv")
		}
		if ReportTypeText != "text" {
			t.Errorf("ReportTypeText = %q, want %q", ReportTypeText, "text")
		}
		if ReportTypeXLSX != "xlsx" {
			t.Errorf("ReportTypeXLSX = %q, want %q", ReportTypeXLSX, "xlsx")
		}
	})

	t.Run("PDF filename resolution from ReportName without extension", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Monthly Sales",
			ReportName: "monthly_sales_2026",
			ReportType: ReportTypePDF,
			Template:   `<p>{{.count}}</p>`,
		}
		records := []map[string]interface{}{{"id": 1}}

		htmlResult, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatal(err)
		}
		pdfFilename := strings.TrimSuffix(htmlResult.Filename, ".html") + ".pdf"
		if pdfFilename != "monthly_sales_2026.pdf" {
			t.Errorf("PDF Filename = %q, want %q", pdfFilename, "monthly_sales_2026.pdf")
		}
	})

	t.Run("PDF filename resolution from ReportName with html extension", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Customer Statement",
			ReportName: "statement.html",
			ReportType: ReportTypePDF,
			Template:   `<p>{{.count}}</p>`,
		}
		records := []map[string]interface{}{{"id": 1}}

		htmlResult, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatal(err)
		}
		pdfFilename := strings.TrimSuffix(htmlResult.Filename, ".html") + ".pdf"
		if pdfFilename != "statement.pdf" {
			t.Errorf("PDF Filename = %q, want %q", pdfFilename, "statement.pdf")
		}
	})

	t.Run("PDF filename fallback to report Name with spaces replaced", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Annual Financial Audit Report 2026",
			ReportName: "",
			ReportType: ReportTypePDF,
			Template:   `<p>{{.count}}</p>`,
		}
		records := []map[string]interface{}{{"id": 1}}

		htmlResult, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatal(err)
		}
		pdfFilename := strings.TrimSuffix(htmlResult.Filename, ".html") + ".pdf"
		if pdfFilename != "Annual_Financial_Audit_Report_2026.pdf" {
			t.Errorf("PDF Filename = %q, want %q", pdfFilename, "Annual_Financial_Audit_Report_2026.pdf")
		}
	})

	t.Run("multi-record tabular document layout foundation", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Partners Directory",
			ReportName: "partners_directory",
			ReportType: ReportTypePDF,
		}

		records := make([]map[string]interface{}, 5)
		for i := 0; i < 5; i++ {
			records[i] = map[string]interface{}{
				"id":    int64(i + 1),
				"name":  fmt.Sprintf("Partner %d", i+1),
				"email": fmt.Sprintf("partner%d@example.com", i+1),
				"city":  "Ulaanbaatar",
			}
		}

		result, err := engine.generateHTML(report, records)
		if err != nil {
			t.Fatalf("generateHTML failed: %v", err)
		}

		content := string(result.Content)
		for i := 1; i <= 5; i++ {
			expectedName := fmt.Sprintf("Partner %d", i)
			expectedEmail := fmt.Sprintf("partner%d@example.com", i)
			if !strings.Contains(content, expectedName) {
				t.Errorf("Missing record name: %s", expectedName)
			}
			if !strings.Contains(content, expectedEmail) {
				t.Errorf("Missing record email: %s", expectedEmail)
			}
		}
		if !strings.Contains(content, "Total Records: 5") {
			t.Error("Total records count mismatch in output")
		}
	})

	t.Run("large record set document generation performance and output integrity", func(t *testing.T) {
		report := &ReportAction{
			Name:       "Bulk Transaction Log",
			ReportName: "transactions_bulk",
			ReportType: ReportTypePDF,
		}

		recordCount := 200
		records := make([]map[string]interface{}, recordCount)
		for i := 0; i < recordCount; i++ {
			records[i] = map[string]interface{}{
				"ref":    fmt.Sprintf("TX-%05d", i+1),
				"amount": 100.0 + float64(i),
				"status": "completed",
			}
		}

		start := time.Now()
		result, err := engine.generateHTML(report, records)
		duration := time.Since(start)

		if err != nil {
			t.Fatalf("Bulk generation failed: %v", err)
		}
		if duration > 2*time.Second {
			t.Errorf("Bulk report generation took too long: %v", duration)
		}

		content := string(result.Content)
		if !strings.Contains(content, "Total Records: 200") {
			t.Error("Bulk total records count mismatch")
		}
		if !strings.Contains(content, "TX-00001") || !strings.Contains(content, "TX-00200") {
			t.Error("Bulk report missing boundary records")
		}
	})
}

func setupReportTestDB(t *testing.T) (*db.Pool, *registry.Registry) {
	t.Helper()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	// Ensure ir_actions_report table exists
	createTableSQL := `
	CREATE TABLE IF NOT EXISTS ir_actions_report (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		model VARCHAR(255) NOT NULL,
		report_type VARCHAR(32) DEFAULT 'pdf',
		report_name VARCHAR(255),
		template TEXT,
		print_report_name VARCHAR(255),
		multi BOOLEAN DEFAULT FALSE,
		attachment VARCHAR(255),
		binding_model_id INTEGER,
		binding_type VARCHAR(32) DEFAULT 'report',
		active BOOLEAN DEFAULT TRUE,
		create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
	);`
	if _, err := pool.Exec(ctx, createTableSQL); err != nil {
		t.Fatalf("failed to create ir_actions_report table: %v", err)
	}
	// The shared test database already holds the legacy core-migration table
	// (binding_model, no binding_model_id), so CREATE TABLE IF NOT EXISTS is a
	// no-op there and the renamed FK column must be added explicitly.
	if _, err := pool.Exec(ctx, `ALTER TABLE ir_actions_report ADD COLUMN IF NOT EXISTS binding_model_id INTEGER`); err != nil {
		t.Fatalf("failed to add ir_actions_report.binding_model_id: %v", err)
	}

	reg := registry.NewRegistry()
	testutil.RegisterTestModels(t, reg)

	if !reg.Exists("ir.actions.report") {
		fields := map[string]*registry.Field{
			"id":                registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name":              registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
			"model":             registry.NewField("model", "char", "Model", true, false, false, "", "", "", "", nil),
			"report_type":       registry.NewField("report_type", "selection", "Report Type", false, false, false, "", "", "", "", nil),
			"report_name":       registry.NewField("report_name", "char", "Report Name", false, false, false, "", "", "", "", nil),
			"template":          registry.NewField("template", "text", "Template", false, false, false, "", "", "", "", nil),
			"print_report_name": registry.NewField("print_report_name", "char", "Printed Report Name", false, false, false, "", "", "", "", nil),
			"multi":             registry.NewField("multi", "boolean", "Multi Record", false, false, false, "", "", "", "", nil),
			"attachment":        registry.NewField("attachment", "char", "Attachment", false, false, false, "", "", "", "", nil),
			"binding_model_id":  registry.NewField("binding_model_id", "many2one", "Binding Model", false, false, false, "ir.model", "", "", "", nil),
			"binding_type":      registry.NewField("binding_type", "selection", "Binding Type", false, false, false, "", "", "", "", nil),
		}
		if err := reg.Register(registry.NewModel("ir.actions.report", "ir_actions_report", "Report Action", "", fields)); err != nil {
			t.Fatalf("failed to register ir.actions.report: %v", err)
		}
	}

	return pool, reg
}

func TestPDFReportEngine_GenerateIntegration(t *testing.T) {
	pool, reg := setupReportTestDB(t)
	engine := NewReportEngine(pool, reg)
	ctx := context.Background()

	// Insert a test partner record
	partnerID := testutil.GetTestPartnerID(ctx, pool, t)

	t.Run("Generate PDF report with default template", func(t *testing.T) {
		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, active)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id
		`, "Partner Default PDF", "res.partner", "pdf", "partner_default_pdf", true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert PDF report action: %v", err)
		}

		result, err := engine.Generate(ctx, reportID, []int64{partnerID})
		if err != nil {
			t.Fatalf("engine.Generate(pdf) failed: %v", err)
		}

		if result.ContentType != "application/pdf" {
			t.Errorf("result.ContentType = %q, want %q", result.ContentType, "application/pdf")
		}
		if !strings.HasSuffix(result.Filename, ".pdf") {
			t.Errorf("result.Filename = %q, want .pdf suffix", result.Filename)
		}
		if result.Filename != "partner_default_pdf.pdf" {
			t.Errorf("result.Filename = %q, want %q", result.Filename, "partner_default_pdf.pdf")
		}
		// This used to assert the report name appeared as plain text, which only
		// held because the "PDF" was relabelled HTML. It is now a real PDF, so the
		// name is checked in the rendered page text instead.
		if !bytes.HasPrefix(result.Content, []byte("%PDF-")) {
			t.Errorf("content is not a PDF document, starts with %q", string(result.Content[:min(16, len(result.Content))]))
		}
		if bytes.Contains(bytes.ToLower(result.Content), []byte("<html")) {
			t.Error("content is HTML relabelled as PDF")
		}
		if text := pdfExtractText(result.Content); !strings.Contains(text, "Partner Default PDF") {
			t.Errorf("rendered page text missing report name; got: %s", text)
		}
	})

	t.Run("Generate PDF report with custom HTML template", func(t *testing.T) {
		customTmpl := `<!DOCTYPE html>
<html>
<head><title>{{.report.Name}}</title></head>
<body>
    <h1>VIP PARTNER DOSSIER</h1>
    <p>Report Type: {{.report.ReportType}}</p>
    {{range .records}}
    <div class="partner-card">
        <h3>{{.name}}</h3>
        <p>Email: {{.email}}</p>
        <p>Phone: {{.phone}}</p>
    </div>
    {{end}}
</body>
</html>`

		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, template, active)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id
		`, "VIP Partner PDF", "res.partner", "pdf", "vip_partner", customTmpl, true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert custom PDF report: %v", err)
		}

		result, err := engine.Generate(ctx, reportID, []int64{partnerID})
		if err != nil {
			t.Fatalf("engine.Generate(custom pdf) failed: %v", err)
		}

		if result.ContentType != "application/pdf" {
			t.Errorf("ContentType = %q, want %q", result.ContentType, "application/pdf")
		}
		if result.Filename != "vip_partner.pdf" {
			t.Errorf("Filename = %q, want 'vip_partner.pdf'", result.Filename)
		}
		// KNOWN LIMITATION, asserted rather than hidden: a custom HTML template is
		// honoured for html/text output but NOT for PDF. The renderer lays the
		// record data out directly instead of parsing HTML/CSS, so a template's
		// markup does not reach the page. What must hold is that the output is a
		// real PDF carrying the report's data.
		if !bytes.HasPrefix(result.Content, []byte("%PDF-")) {
			t.Error("custom-template PDF is not a PDF document")
		}
		text := pdfExtractText(result.Content)
		if strings.Contains(text, "VIP PARTNER DOSSIER") {
			t.Error("custom HTML template now reaches the PDF; this limitation note is out of date")
		}
		if !strings.Contains(text, "VIP Partner PDF") {
			t.Errorf("rendered page text missing the report name; got: %s", text)
		}
	})

	t.Run("Generate PDF multi-record report", func(t *testing.T) {
		partner2ID := testutil.GetTestPartnerID(ctx, pool, t)
		partner3ID := testutil.GetTestPartnerID(ctx, pool, t)

		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, multi, active)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id
		`, "Partners Multi PDF", "res.partner", "pdf", "partners_multi", true, true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert multi-record PDF report: %v", err)
		}

		result, err := engine.Generate(ctx, reportID, []int64{partnerID, partner2ID, partner3ID})
		if err != nil {
			t.Fatalf("engine.Generate(multi pdf) failed: %v", err)
		}

		if result.ContentType != "application/pdf" {
			t.Errorf("ContentType = %q, want 'application/pdf'", result.ContentType)
		}
		if result.Filename != "partners_multi.pdf" {
			t.Errorf("Filename = %q, want 'partners_multi.pdf'", result.Filename)
		}
		if !bytes.HasPrefix(result.Content, []byte("%PDF-")) {
			t.Error("multi-record PDF is not a PDF document")
		}
		text := pdfExtractText(result.Content)
		if !strings.Contains(text, "3 record(s)") {
			t.Errorf("rendered page text missing the record count; got: %s", text)
		}
	})

	t.Run("Generate HTML report format", func(t *testing.T) {
		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, active)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id
		`, "Partner HTML Report", "res.partner", "html", "partner_html", true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert HTML report: %v", err)
		}

		result, err := engine.Generate(ctx, reportID, []int64{partnerID})
		if err != nil {
			t.Fatalf("engine.Generate(html) failed: %v", err)
		}
		if result.ContentType != "text/html; charset=utf-8" {
			t.Errorf("ContentType = %q, want 'text/html; charset=utf-8'", result.ContentType)
		}
		if result.Filename != "partner_html.html" {
			t.Errorf("Filename = %q, want 'partner_html.html'", result.Filename)
		}
	})

	t.Run("Generate CSV report format", func(t *testing.T) {
		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, active)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id
		`, "Partner CSV Report", "res.partner", "csv", "partner_csv", true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert CSV report: %v", err)
		}

		result, err := engine.Generate(ctx, reportID, []int64{partnerID})
		if err != nil {
			t.Fatalf("engine.Generate(csv) failed: %v", err)
		}
		if result.ContentType != "text/csv; charset=utf-8" {
			t.Errorf("ContentType = %q, want 'text/csv; charset=utf-8'", result.ContentType)
		}
		if result.Filename != "partner_csv.csv" {
			t.Errorf("Filename = %q, want 'partner_csv.csv'", result.Filename)
		}
	})

	t.Run("Generate Plain Text report format", func(t *testing.T) {
		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, active)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id
		`, "Partner Text Report", "res.partner", "text", "partner_text", true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert Text report: %v", err)
		}

		result, err := engine.Generate(ctx, reportID, []int64{partnerID})
		if err != nil {
			t.Fatalf("engine.Generate(text) failed: %v", err)
		}
		if result.ContentType != "text/plain; charset=utf-8" {
			t.Errorf("ContentType = %q, want 'text/plain; charset=utf-8'", result.ContentType)
		}
		if result.Filename != "partner_text.txt" {
			t.Errorf("Filename = %q, want 'partner_text.txt'", result.Filename)
		}
	})

	t.Run("Generate PDF report with invalid template fails during generation", func(t *testing.T) {
		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, template, active)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id
		`, "Broken PDF Report", "res.partner", "pdf", "broken_pdf", `<h1>{{.invalid`, true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert broken report: %v", err)
		}

		_, err = engine.Generate(ctx, reportID, []int64{partnerID})
		if err == nil {
			t.Error("Expected error when generating report with invalid template")
		}
		if !strings.Contains(err.Error(), "failed to parse template") {
			t.Errorf("Expected 'failed to parse template' error, got: %v", err)
		}
	})

	t.Run("Generate PDF report with NULL report_type defaults to PDF", func(t *testing.T) {
		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, print_report_name, multi, active)
			VALUES ($1, $2, NULL, $3, $4, $5, $6)
			RETURNING id
		`, "Defaulted Null Type PDF", "res.partner", "null_type_pdf", "Printable Name", true, true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert report: %v", err)
		}

		result, err := engine.Generate(ctx, reportID, []int64{partnerID})
		if err != nil {
			t.Fatalf("Failed to generate report: %v", err)
		}
		if result.ContentType != "application/pdf" {
			t.Errorf("Expected default PDF ContentType, got: %q", result.ContentType)
		}
		if result.Filename != "null_type_pdf.pdf" {
			t.Errorf("Expected 'null_type_pdf.pdf', got: %q", result.Filename)
		}
	})

	t.Run("Generate PDF report without report_name falls back to Name with underscores", func(t *testing.T) {
		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, active)
			VALUES ($1, $2, $3, NULL, $4)
			RETURNING id
		`, "Corporate Partner Dossier", "res.partner", "pdf", true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert report: %v", err)
		}

		result, err := engine.Generate(ctx, reportID, []int64{partnerID})
		if err != nil {
			t.Fatalf("Failed to generate report: %v", err)
		}
		if result.Filename != "Corporate_Partner_Dossier.pdf" {
			t.Errorf("Expected 'Corporate_Partner_Dossier.pdf', got: %q", result.Filename)
		}
	})

	t.Run("Generate error when report not found", func(t *testing.T) {
		_, err := engine.Generate(ctx, 999999999, []int64{partnerID})
		if err == nil {
			t.Error("Expected error for non-existent report ID")
		}
		if !strings.Contains(err.Error(), "report not found") {
			t.Errorf("Error should mention 'report not found', got: %v", err)
		}
	})

	t.Run("Generate error when model not in registry", func(t *testing.T) {
		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, active)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id
		`, "Unregistered Model Report", "non_existent.model", "pdf", "unregistered", true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert report: %v", err)
		}

		_, err = engine.Generate(ctx, reportID, []int64{partnerID})
		if err == nil {
			t.Error("Expected error for unregistered model")
		}
		if !strings.Contains(err.Error(), "model non_existent.model not found") {
			t.Errorf("Error should mention model not found, got: %v", err)
		}
	})

	t.Run("Generate error when no records match IDs", func(t *testing.T) {
		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, active)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id
		`, "Empty Records Report", "res.partner", "pdf", "empty_records", true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert report: %v", err)
		}

		_, err = engine.Generate(ctx, reportID, []int64{999999999})
		if err == nil {
			t.Error("Expected error when no records found")
		}
		if !strings.Contains(err.Error(), "no records found") {
			t.Errorf("Error should mention 'no records found', got: %v", err)
		}
	})

	t.Run("Generate error when report type is unsupported", func(t *testing.T) {
		var reportID int64
		err := pool.QueryRow(ctx, `
			INSERT INTO ir_actions_report (name, model, report_type, report_name, active)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id
		`, "Unsupported Format Report", "res.partner", "xlsx", "unsupported_fmt", true).Scan(&reportID)
		if err != nil {
			t.Fatalf("Failed to insert report: %v", err)
		}

		_, err = engine.Generate(ctx, reportID, []int64{partnerID})
		if err == nil {
			t.Error("Expected error for unsupported report type")
		}
		if !strings.Contains(err.Error(), "unsupported report type") {
			t.Errorf("Error should mention 'unsupported report type', got: %v", err)
		}
	})
}

func TestPDFReportTemplateFuncs_Extended(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}
	funcs := engine.templateFuncs()

	t.Run("formatDate table driven", func(t *testing.T) {
		fn := funcs["formatDate"].(func(time.Time) string)
		tests := []struct {
			name     string
			input    time.Time
			expected string
		}{
			{"standard date", time.Date(2026, 8, 26, 12, 0, 0, 0, time.UTC), "2026-08-26"},
			{"leap day", time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC), "2024-02-29"},
			{"year end", time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC), "2025-12-31"},
			{"zero time", time.Time{}, "0001-01-01"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got := fn(tt.input)
				if got != tt.expected {
					t.Errorf("formatDate(%v) = %q, want %q", tt.input, got, tt.expected)
				}
			})
		}
	})

	t.Run("formatDateTime table driven", func(t *testing.T) {
		fn := funcs["formatDateTime"].(func(time.Time) string)
		tests := []struct {
			name     string
			input    time.Time
			expected string
		}{
			{"standard datetime", time.Date(2026, 8, 26, 15, 45, 30, 0, time.UTC), "2026-08-26 15:45:30"},
			{"midnight", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), "2026-01-01 00:00:00"},
			{"end of day", time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC), "2026-12-31 23:59:59"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got := fn(tt.input)
				if got != tt.expected {
					t.Errorf("formatDateTime(%v) = %q, want %q", tt.input, got, tt.expected)
				}
			})
		}
	})

	t.Run("formatNumber table driven", func(t *testing.T) {
		fn := funcs["formatNumber"].(func(interface{}) string)
		tests := []struct {
			name     string
			input    interface{}
			expected string
		}{
			{"int zero", 0, "0"},
			{"int positive", 12345, "12345"},
			{"int negative", -99, "-99"},
			{"int64", int64(9876543210), "9876543210"},
			{"float positive", 123.456, "123.456"},
			{"float zero", 0.0, "0"},
			{"string number", "500", "500"},
			{"nil value", nil, "<nil>"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got := fn(tt.input)
				if got != tt.expected {
					t.Errorf("formatNumber(%v) = %q, want %q", tt.input, got, tt.expected)
				}
			})
		}
	})

	t.Run("string helpers table driven", func(t *testing.T) {
		upperFn := funcs["upper"].(func(string) string)
		lowerFn := funcs["lower"].(func(string) string)
		titleFn := funcs["title"].(func(string) string)

		tests := []struct {
			input     string
			wantUpper string
			wantLower string
			wantTitle string
		}{
			{"hello world", "HELLO WORLD", "hello world", "Hello World"},
			{"MIXED Case 123", "MIXED CASE 123", "mixed case 123", "MIXED Case 123"},
			{"", "", "", ""},
			{"invoice_report", "INVOICE_REPORT", "invoice_report", "Invoice_report"},
		}
		for _, tt := range tests {
			if got := upperFn(tt.input); got != tt.wantUpper {
				t.Errorf("upper(%q) = %q, want %q", tt.input, got, tt.wantUpper)
			}
			if got := lowerFn(tt.input); got != tt.wantLower {
				t.Errorf("lower(%q) = %q, want %q", tt.input, got, tt.wantLower)
			}
			if got := titleFn(tt.input); got != tt.wantTitle {
				t.Errorf("title(%q) = %q, want %q", tt.input, got, tt.wantTitle)
			}
		}
	})

	t.Run("formatDecimal and formatCurrency", func(t *testing.T) {
		decFn := funcs["formatDecimal"].(func(interface{}, int) string)
		currFn := funcs["formatCurrency"].(func(interface{}, ...string) string)

		if got := decFn(123.4567, 2); got != "123.46" {
			t.Errorf("formatDecimal(123.4567, 2) = %q, want 123.46", got)
		}
		if got := decFn(10, 2); got != "10.00" {
			t.Errorf("formatDecimal(10, 2) = %q, want 10.00", got)
		}

		if got := currFn(123.45); got != "$123.45" {
			t.Errorf("formatCurrency(123.45) = %q, want $123.45", got)
		}
		if got := currFn(123.45, "€"); got != "€123.45" {
			t.Errorf("formatCurrency(123.45, €) = %q, want €123.45", got)
		}
	})

	t.Run("arithmetic and utility helpers", func(t *testing.T) {
		addFn := funcs["add"].(func(interface{}, interface{}) float64)
		subFn := funcs["sub"].(func(interface{}, interface{}) float64)
		mulFn := funcs["mul"].(func(interface{}, interface{}) float64)
		divFn := funcs["div"].(func(interface{}, interface{}) float64)
		joinFn := funcs["join"].(func(string, []string) string)
		defFn := funcs["default"].(func(interface{}, interface{}) interface{})

		if got := addFn(10, 5); got != 15 {
			t.Errorf("add(10, 5) = %v, want 15", got)
		}
		if got := subFn(10, 5); got != 5 {
			t.Errorf("sub(10, 5) = %v, want 5", got)
		}
		if got := mulFn(10, 5); got != 50 {
			t.Errorf("mul(10, 5) = %v, want 50", got)
		}
		if got := divFn(10, 2); got != 5 {
			t.Errorf("div(10, 2) = %v, want 5", got)
		}
		if got := divFn(10, 0); got != 0 {
			t.Errorf("div(10, 0) = %v, want 0", got)
		}

		if got := joinFn(", ", []string{"a", "b", "c"}); got != "a, b, c" {
			t.Errorf("join = %q, want 'a, b, c'", got)
		}

		if got := defFn("fallback", nil); got != "fallback" {
			t.Errorf("default(fallback, nil) = %v, want fallback", got)
		}
		if got := defFn("fallback", "value"); got != "value" {
			t.Errorf("default(fallback, value) = %v, want value", got)
		}
	})
}

func TestReportEngine_Lifecycle_Extended(t *testing.T) {
	old := globalEngine
	defer func() { globalEngine = old }()

	// Test GetReportEngine when initialized
	mockEngine := &ReportEngine{}
	globalEngine = mockEngine
	got := GetReportEngine()
	if got != mockEngine {
		t.Errorf("GetReportEngine() = %v, want %v", got, mockEngine)
	}

	// Test GetReportEngineOrNil when initialized
	if gotOrNil := GetReportEngineOrNil(); gotOrNil != mockEngine {
		t.Errorf("GetReportEngineOrNil() = %v, want %v", gotOrNil, mockEngine)
	}

	// Test GetReportEngineOrNil when uninitialized
	globalEngine = nil
	if gotOrNil := GetReportEngineOrNil(); gotOrNil != nil {
		t.Errorf("GetReportEngineOrNil() = %v, want nil", gotOrNil)
	}
}
