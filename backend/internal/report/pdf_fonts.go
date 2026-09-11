package report

import (
	_ "embed"

	"github.com/go-pdf/fpdf"
)

// DejaVu Sans is vendored under fonts/ with its licence (Bitstream Vera plus
// the Arev additions, both freely redistributable) so the PDF renderer can
// write text verbatim instead of transliterating every rune outside ASCII to
// '?'. Only the regular and bold faces are embedded; the renderer uses bold for
// the title and column headers.
//
//go:embed fonts/DejaVuSans.ttf
var dejaVuSansRegular []byte

//go:embed fonts/DejaVuSans-Bold.ttf
var dejaVuSansBold []byte

// pdfFontFamily is the family name the embedded faces are registered under and
// set with SetFont for every run of text.
const pdfFontFamily = "DejaVuSans"

// registerPDFFonts loads the embedded TrueType faces into a document.
// AddUTF8FontFromBytes is used rather than AddUTF8Font because the face is
// compiled into the binary via go:embed, so the renderer has no dependency on a
// font file being present at run time. It must be called before any width
// measurement or text drawing.
func registerPDFFonts(pdf *fpdf.Fpdf) {
	pdf.AddUTF8FontFromBytes(pdfFontFamily, "", dejaVuSansRegular)
	pdf.AddUTF8FontFromBytes(pdfFontFamily, "B", dejaVuSansBold)
}
