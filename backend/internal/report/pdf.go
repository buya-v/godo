package report

import (
	"bytes"
	"fmt"
	"html/template"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-pdf/fpdf"
)

// PDF page geometry, in millimetres. A4 landscape is used because reports are
// record tables and width is the scarce dimension.
//
// fpdf takes Size in PORTRAIT terms and swaps the two itself when the
// orientation is landscape, so the sizes handed to it are the portrait ones and
// pdfPageWidth below is the width the page actually ends up with.
const (
	pdfPortraitWidth  = 210.0
	pdfPortraitHeight = 297.0

	pdfPageWidth   = pdfPortraitHeight
	pdfPageHeight  = pdfPortraitWidth
	pdfMarginLeft  = 10.0
	pdfMarginTop   = 12.0
	pdfMarginRight = 10.0
	pdfRowHeight   = 6.0

	// Bounds on a single column's natural width, before the set is scaled to the
	// page. The ceiling stops one long free-text column from starving the rest.
	pdfMinColumnWidth = 12.0
	pdfMaxColumnWidth = 60.0
)

// generatePDF renders records into a real PDF document.
//
// It deliberately does not try to convert the report's HTML template. Nothing
// in the Go ecosystem parses arbitrary HTML/CSS into PDF without shelling out
// to wkhtmltopdf or a headless browser, and producing a document that opens is
// worth more than reproducing a template's styling. The record data is laid out
// directly as a paginated table.
func (e *ReportEngine) generatePDF(report *ReportAction, records []map[string]interface{}) (*ReportResult, error) {
	if len(records) == 0 {
		return nil, fmt.Errorf("no records to export")
	}

	// The PDF renderer does not use the report's HTML template, but a stored
	// template that cannot be parsed is a broken report definition and the user
	// should hear about it rather than get output that quietly ignores it. This
	// keeps the same error the html and text formats raise.
	if report.Template != "" {
		if _, err := template.New("report").Funcs(e.templateFuncs()).Parse(report.Template); err != nil {
			return nil, fmt.Errorf("failed to parse template: %w", err)
		}
	}

	columns := reportColumns(records)
	title := report.Name
	if title == "" {
		title = report.Model
	}

	pdf := fpdf.NewCustom(&fpdf.InitType{
		OrientationStr: "L",
		UnitStr:        "mm",
		Size:           fpdf.SizeType{Wd: pdfPortraitWidth, Ht: pdfPortraitHeight},
	})
	pdf.SetMargins(pdfMarginLeft, pdfMarginTop, pdfMarginRight)
	pdf.SetAutoPageBreak(true, 15)
	pdf.SetTitle(title, true)
	pdf.SetCreator("godo", true)

	usableWidth := pdfPageWidth - pdfMarginLeft - pdfMarginRight
	colWidths := computeColumnWidths(pdf, columns, records, usableWidth)

	// The header row is repeated on every page, so it is drawn from the page
	// header callback rather than once at the top of the document.
	generatedAt := time.Now()
	pdf.SetHeaderFunc(func() {
		pdf.SetY(pdfMarginTop)
		pdf.SetFont("Helvetica", "B", 14)
		pdf.CellFormat(usableWidth, 8, pdfText(title), "", 1, "L", false, 0, "")

		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(110, 110, 110)
		subtitle := fmt.Sprintf("%s  -  %d record(s)  -  generated %s",
			report.Model, len(records), generatedAt.Format("2006-01-02 15:04:05"))
		pdf.CellFormat(usableWidth, 5, pdfText(subtitle), "", 1, "L", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
		pdf.Ln(2)

		pdf.SetFont("Helvetica", "B", 8)
		pdf.SetFillColor(232, 232, 232)
		for i, col := range columns {
			pdf.CellFormat(colWidths[i], pdfRowHeight, pdfCell(col, colWidths[i], pdf), "1", 0, "L", true, 0, "")
		}
		pdf.Ln(-1)
	})

	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(110, 110, 110)
		pdf.CellFormat(usableWidth, 6, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()), "", 0, "C", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
	})
	pdf.AliasNbPages("{nb}")

	pdf.AddPage()
	pdf.SetFont("Helvetica", "", 8)
	for i, record := range records {
		// Zebra striping survives a black-and-white print and makes a wide row
		// readable across the page.
		fill := i%2 == 1
		if fill {
			pdf.SetFillColor(246, 246, 246)
		}
		for i, col := range columns {
			pdf.CellFormat(colWidths[i], pdfRowHeight, pdfCell(formatReportValue(record[col]), colWidths[i], pdf), "1", 0, "L", fill, 0, "")
		}
		pdf.Ln(-1)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("failed to render PDF: %w", err)
	}

	filename := report.ReportName
	if filename == "" {
		filename = strings.ReplaceAll(report.Name, " ", "_")
	}
	filename = strings.TrimSuffix(filename, ".html")
	if !strings.HasSuffix(filename, ".pdf") {
		filename += ".pdf"
	}

	return &ReportResult{
		Content:     buf.Bytes(),
		ContentType: "application/pdf",
		Filename:    filename,
	}, nil
}

// reportColumns returns the column order for a report. Ranging over a map gives
// a different order on every call, so the identifying columns are pinned to the
// front and the rest sorted, making a report reproducible.
func reportColumns(records []map[string]interface{}) []string {
	if len(records) == 0 {
		return nil
	}

	seen := make(map[string]bool, len(records[0]))
	for key := range records[0] {
		seen[key] = true
	}

	var columns []string
	for _, preferred := range []string{"id", "name", "display_name"} {
		if seen[preferred] {
			columns = append(columns, preferred)
			delete(seen, preferred)
		}
	}

	rest := make([]string, 0, len(seen))
	for key := range seen {
		rest = append(rest, key)
	}
	sort.Strings(rest)

	return append(columns, rest...)
}

// formatReportValue renders a field value as the text of one table cell.
func formatReportValue(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case time.Time:
		return v.Format("2006-01-02 15:04:05")
	case bool:
		if v {
			return "Yes"
		}
		return "No"
	case string:
		return v
	default:
		return fmt.Sprintf("%v", v)
	}
}

// pdfText keeps only what the base-14 fonts can encode. fpdf writes
// single-byte encodings, so a multi-byte rune would otherwise be emitted as
// mojibake; replacing it with '?' is honest about what was dropped.
func pdfText(s string) string {
	if utf8.RuneCountInString(s) == len(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 128 {
			b.WriteRune(r)
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}

// pdfCell prepares a value for a fixed-width cell, truncating with an ellipsis
// so a long value cannot bleed over the column that follows it.
func pdfCell(s string, width float64, pdf *fpdf.Fpdf) string {
	s = pdfText(strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "\r", ""))
	// Leave a little padding inside the cell border.
	limit := width - 2
	if pdf.GetStringWidth(s) <= limit {
		return s
	}
	for len(s) > 1 {
		s = s[:len(s)-1]
		if pdf.GetStringWidth(s+"...") <= limit {
			return s + "..."
		}
	}
	return s
}

// computeColumnWidths sizes each column to the widest thing it has to show,
// then scales the set to the page. Splitting the width evenly instead made a
// narrow column like "id" waste space a date column needed, and truncated
// "2026-09-10 15:05:15" down to "2026-09-0...".
//
// Widths are measured with the header font, the wider of the two, so a bold
// header is never clipped by a width chosen from the lighter body text.
func computeColumnWidths(pdf *fpdf.Fpdf, columns []string, records []map[string]interface{}, usableWidth float64) []float64 {
	pdf.SetFont("Helvetica", "B", 8)

	// Sampling rather than measuring every row: a report can hold thousands of
	// records and the widest of the first few hundred is a good enough guide.
	const sampleSize = 200

	widths := make([]float64, len(columns))
	total := 0.0
	for i, col := range columns {
		natural := pdf.GetStringWidth(pdfText(col))
		for j, record := range records {
			if j >= sampleSize {
				break
			}
			cell := pdfText(formatReportValue(record[col]))
			if w := pdf.GetStringWidth(cell); w > natural {
				natural = w
			}
		}
		// Cell padding, plus a ceiling so one long free-text column cannot
		// squeeze every other column off the page.
		natural += 3
		if natural < pdfMinColumnWidth {
			natural = pdfMinColumnWidth
		}
		if natural > pdfMaxColumnWidth {
			natural = pdfMaxColumnWidth
		}
		widths[i] = natural
		total += natural
	}

	// Scale to the page: down when the natural widths overflow it, up when they
	// leave it short, so the table always spans the full text area.
	if total > 0 {
		scale := usableWidth / total
		for i := range widths {
			widths[i] *= scale
		}
	}
	return widths
}
