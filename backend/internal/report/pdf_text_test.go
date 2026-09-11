package report

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strings"
	"testing"
	"unicode/utf16"
)

var (
	pdfStreamRe = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)
	// Text-showing operators: (literal) Tj and [(a) -1 (b)] TJ.
	pdfShowTextRe = regexp.MustCompile(`\((?:\\.|[^\\()])*\)`)
	pdfMediaBoxRe = regexp.MustCompile(`/MediaBox \[([^\]]+)\]`)
)

// pdfExtractText pulls the visible text out of a PDF produced by this package.
// fpdf writes page content as Flate-compressed streams, so asserting on the raw
// bytes would only prove the file is opaque. This decompresses each stream and
// collects the arguments of the text-showing operators, which is enough to
// check that a report's title and its records really reached the page.
func pdfExtractText(content []byte) string {
	var out strings.Builder
	for _, match := range pdfStreamRe.FindAllSubmatch(content, -1) {
		raw := match[1]
		reader, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			// Uncompressed stream (fonts, metadata): read it as-is.
			out.Write(raw)
			continue
		}
		decoded, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			continue
		}
		for _, lit := range pdfShowTextRe.FindAll(decoded, -1) {
			// The report is drawn with the embedded UTF-8 font, so fpdf emits
			// every string as UTF-16BE, escaped for the PDF literal-string
			// grammar. Undo both to recover the text that was typed.
			out.WriteString(decodePDFString(lit[1 : len(lit)-1]))
			out.WriteString(" ")
		}
	}
	return out.String()
}

// decodePDFString turns the raw bytes between a PDF literal string's
// parentheses into a Go string: it reverses fpdf's escapes, then decodes the
// UTF-16BE payload that the UTF-8 font produces. Non-UTF-16 input (an odd byte
// count) is returned escaped-unwrapped rather than dropped.
func decodePDFString(b []byte) string {
	unescaped := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' || i+1 >= len(b) {
			unescaped = append(unescaped, b[i])
			continue
		}
		i++
		switch b[i] {
		case 'n':
			unescaped = append(unescaped, '\n')
		case 'r':
			unescaped = append(unescaped, '\r')
		case 't':
			unescaped = append(unescaped, '\t')
		default:
			unescaped = append(unescaped, b[i])
		}
	}
	if len(unescaped)%2 != 0 {
		return string(unescaped)
	}
	units := make([]uint16, len(unescaped)/2)
	for i := range units {
		units[i] = uint16(unescaped[2*i])<<8 | uint16(unescaped[2*i+1])
	}
	return string(utf16.Decode(units))
}

// A report whose data contains non-ASCII characters must reach the page
// unchanged. The renderer previously transliterated every rune outside ASCII to
// '?', so "Ünïcode" came back as "?n?code"; the embedded DejaVu face and the
// UTF-16 text encoding are what preserve it.
func TestGeneratePDFPreservesNonASCIIText(t *testing.T) {
	t.Parallel()
	engine := &ReportEngine{}
	const unicode = "Ünïcode"
	records := []map[string]interface{}{
		{"id": int64(1), "name": unicode},
		{"id": int64(2), "name": "Ça va, Zürich"},
	}

	result, err := engine.generatePDF(&ReportAction{Name: unicode, Model: "res.partner"}, records)
	if err != nil {
		t.Fatalf("generatePDF returned an error: %v", err)
	}

	text := pdfExtractText(result.Content)
	for _, want := range []string{unicode, "Ça va, Zürich"} {
		if !strings.Contains(text, want) {
			t.Errorf("rendered page text is missing non-ASCII %q; got: %s", want, text)
		}
	}
	if strings.Contains(text, "?n?code") {
		t.Error("non-ASCII text was transliterated to '?'")
	}
}

// pdfMediaBox returns the first /MediaBox declaration, as "x0 y0 x1 y1".
func pdfMediaBox(content []byte) string {
	m := pdfMediaBoxRe.FindSubmatch(content)
	if m == nil {
		return ""
	}
	return string(m[1])
}
