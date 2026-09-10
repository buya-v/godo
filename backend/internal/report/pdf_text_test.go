package report

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strings"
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
			text := string(lit[1 : len(lit)-1])
			text = strings.ReplaceAll(text, `\(`, "(")
			text = strings.ReplaceAll(text, `\)`, ")")
			text = strings.ReplaceAll(text, `\\`, `\`)
			out.WriteString(text)
			out.WriteString(" ")
		}
	}
	return out.String()
}

// pdfMediaBox returns the first /MediaBox declaration, as "x0 y0 x1 y1".
func pdfMediaBox(content []byte) string {
	m := pdfMediaBoxRe.FindSubmatch(content)
	if m == nil {
		return ""
	}
	return string(m[1])
}
