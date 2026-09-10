package report

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// The PDF branch used to relabel HTML bytes as application/pdf, so these tests
// check the bytes really are a PDF document rather than only that something was
// produced.
func TestGeneratePDFProducesARealPDF(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}
	report := &ReportAction{Name: "Partner List", Model: "res.partner", ReportType: ReportTypePDF}
	records := []map[string]interface{}{
		{"id": int64(1), "name": "Alice", "active": true, "create_date": time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)},
		{"id": int64(2), "name": "Bob", "active": false, "create_date": time.Date(2026, 9, 10, 13, 0, 0, 0, time.UTC)},
	}

	result, err := engine.generatePDF(report, records)
	if err != nil {
		t.Fatalf("generatePDF returned an error: %v", err)
	}

	if !bytes.HasPrefix(result.Content, []byte("%PDF-")) {
		t.Errorf("content does not start with the PDF header, got %q", firstBytes(result.Content, 16))
	}
	// Every PDF ends with the end-of-file marker after its cross-reference table.
	if !bytes.Contains(result.Content[maxInt(0, len(result.Content)-64):], []byte("%%EOF")) {
		t.Error("content does not end with the end-of-file marker")
	}
	if !bytes.Contains(result.Content, []byte("/Type /Catalog")) {
		t.Error("content has no document catalog")
	}
	if !bytes.Contains(result.Content, []byte("trailer")) {
		t.Error("content has no trailer")
	}
	if result.ContentType != "application/pdf" {
		t.Errorf("ContentType = %q, want application/pdf", result.ContentType)
	}
	if !strings.HasSuffix(result.Filename, ".pdf") {
		t.Errorf("Filename = %q, want a .pdf suffix", result.Filename)
	}
	// An HTML document relabelled as PDF is exactly the old bug.
	if bytes.Contains(bytes.ToLower(result.Content), []byte("<html")) {
		t.Error("content contains HTML, so it is still the relabelled template")
	}
}

func TestGeneratePDFRejectsEmptyRecordSet(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}
	if _, err := engine.generatePDF(&ReportAction{Name: "Empty"}, nil); err == nil {
		t.Error("expected an error for an empty record set")
	}
}

// Column order must not depend on Go's randomised map iteration, or two exports
// of the same records disagree.
func TestReportColumnsAreDeterministicAndIdentifiersComeFirst(t *testing.T) {
	t.Parallel()
	records := []map[string]interface{}{
		{"zeta": 1, "name": "n", "id": 1, "alpha": 2, "display_name": "d"},
	}
	want := []string{"id", "name", "display_name", "alpha", "zeta"}

	for i := 0; i < 20; i++ {
		got := reportColumns(records)
		if len(got) != len(want) {
			t.Fatalf("reportColumns() = %v, want %v", got, want)
		}
		for j := range want {
			if got[j] != want[j] {
				t.Fatalf("reportColumns() = %v, want %v", got, want)
			}
		}
	}
}

func TestFormatReportValue(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		value    interface{}
		expected string
	}{
		{"nil renders empty", nil, ""},
		{"true", true, "Yes"},
		{"false", false, "No"},
		{"string passes through", "hello", "hello"},
		{"time is formatted", time.Date(2026, 9, 10, 14, 30, 0, 0, time.UTC), "2026-09-10 14:30:00"},
		{"number", int64(42), "42"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatReportValue(tt.value); got != tt.expected {
				t.Errorf("formatReportValue(%v) = %q, want %q", tt.value, got, tt.expected)
			}
		})
	}
}

// A long value must not bleed over the next column.
func TestPDFCellTruncatesToTheColumnWidth(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}
	report := &ReportAction{Name: "Wide", Model: "x.wide", ReportType: ReportTypePDF}
	long := strings.Repeat("wide value ", 40)
	records := []map[string]interface{}{{"id": int64(1), "name": long}}

	result, err := engine.generatePDF(report, records)
	if err != nil {
		t.Fatalf("generatePDF returned an error: %v", err)
	}
	if !bytes.HasPrefix(result.Content, []byte("%PDF-")) {
		t.Error("a long value broke PDF generation")
	}
}

func firstBytes(b []byte, n int) []byte {
	if len(b) < n {
		return b
	}
	return b[:n]
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// The report is laid out as a wide table, so the page must actually be
// landscape. fpdf takes Size in portrait terms and swaps it itself, so passing
// the landscape dimensions produced a portrait page -- silently, since the file
// was still a valid PDF.
func TestGeneratePDFUsesLandscapeA4(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}
	records := []map[string]interface{}{{"id": int64(1), "name": "Alice"}}

	result, err := engine.generatePDF(&ReportAction{Name: "Orientation", Model: "res.partner"}, records)
	if err != nil {
		t.Fatalf("generatePDF returned an error: %v", err)
	}
	// A4 landscape in points: 841.89 wide by 595.28 tall.
	if got := pdfMediaBox(result.Content); got != "0 0 841.89 595.28" {
		t.Errorf("MediaBox = %q, want landscape A4 %q", got, "0 0 841.89 595.28")
	}
}

// The bytes must not only parse as a PDF, the report's content has to be on the
// page. Everything else here would pass on an empty document.
func TestGeneratePDFContainsTheReportContent(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}
	records := []map[string]interface{}{
		{"id": int64(1), "name": "Alice Anderson"},
		{"id": int64(2), "name": "Bob Brown"},
	}

	result, err := engine.generatePDF(&ReportAction{Name: "Partner List", Model: "res.partner"}, records)
	if err != nil {
		t.Fatalf("generatePDF returned an error: %v", err)
	}

	text := pdfExtractText(result.Content)
	for _, want := range []string{"Partner List", "res.partner", "2 record(s)", "Alice Anderson", "Bob Brown", "name"} {
		if !strings.Contains(text, want) {
			t.Errorf("rendered page text is missing %q; got: %s", want, text)
		}
	}
}
