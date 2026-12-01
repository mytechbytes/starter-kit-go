package billing

// Writing on the page. Latin, Greek and Cyrillic are set as text with the Go fonts. Devanagari needs shaping, in which
// letters join and signs move around them, which the PDF library does not do: it is shaped here and drawn as outlines.
// Such words look right, and cannot be searched for or copied out of the document.

import (
	"bytes"
	_ "embed"
	"strings"
	"sync"
	"unicode"

	"codeberg.org/go-pdf/fpdf"
	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/NotoSansDevanagari-Regular.ttf
var devanagariRegular []byte

//go:embed fonts/NotoSansDevanagari-Bold.ttf
var devanagariBold []byte

type devanagariFonts struct{ regular, bold *font.Font }

// The fonts are read once; each document draws through faces of its own, which keep what they have looked up.
var devanagariFont = sync.OnceValues(func() (devanagariFonts, error) {
	var fonts devanagariFonts
	regular, err := font.ParseTTF(bytes.NewReader(devanagariRegular))
	if err != nil {
		return fonts, err
	}
	bold, err := font.ParseTTF(bytes.NewReader(devanagariBold))
	if err != nil {
		return fonts, err
	}
	return devanagariFonts{regular.Font, bold.Font}, nil
})

const virama = '्'

// devanagari reports whether a character is drawn from the Devanagari font: that script, and the rupee sign, which the
// other fonts lack.
func devanagari(r rune) bool {
	return r >= 0x0900 && r <= 0x097f || r >= 0x1cd0 && r <= 0x1cff || r >= 0xa8e0 && r <= 0xa8ff || r == '\u20b9'
}

// joiner reports whether a character only says how its neighbours join.
func joiner(r rune) bool { return r == '‌' || r == '‍' }

type run struct {
	text    []rune
	complex bool
}

// runs cuts a line where it changes between what needs shaping and what does not.
func runs(text string) []run {
	var out []run
	for _, r := range text {
		complex := devanagari(r) || joiner(r) && len(out) > 0 && out[len(out)-1].complex
		if len(out) == 0 || out[len(out)-1].complex != complex {
			out = append(out, run{complex: complex})
		}
		out[len(out)-1].text = append(out[len(out)-1].text, r)
	}
	return out
}

func needsShaping(text string) bool { return strings.ContainsFunc(text, devanagari) }

// page writes on a document.
type page struct {
	doc    *fpdf.Fpdf
	faces  [2]*font.Face // regular and bold
	shaper shaping.HarfbuzzShaper
	bold   bool
}

func newPage(doc *fpdf.Fpdf) (*page, error) {
	fonts, err := devanagariFont()
	if err != nil {
		return nil, err
	}
	return &page{doc: doc, faces: [2]*font.Face{font.NewFace(fonts.regular), font.NewFace(fonts.bold)}}, nil
}

// font sets how what follows is written: quiet is the colour of what matters less.
func (p *page) font(style string, size float64, quiet bool) {
	p.bold = style == "B"
	p.doc.SetFont("go", style, size)
	r, g, b := 20, 24, 33
	if quiet {
		r, g, b = 100, 105, 115
	}
	p.doc.SetTextColor(r, g, b)
	p.doc.SetFillColor(r, g, b) // shaped words are filled shapes
}

func (p *page) face() *font.Face {
	if p.bold {
		return p.faces[1]
	}
	return p.faces[0]
}

// shape returns the glyphs of a run, measured in the font's own units, and the length of one of them on the page.
func (p *page) shape(text []rune) (shaping.Output, float64) {
	face := p.face()
	units := int(face.Upem())
	_, em := p.doc.GetFontSize()
	out := p.shaper.Shape(shaping.Input{
		Text: text, RunStart: 0, RunEnd: len(text), Direction: di.DirectionLTR, Face: face, Size: fixed.I(units),
		Script: language.Devanagari, Language: language.NewLanguage("hi"),
	})
	return out, em / float64(units)
}

func points(v fixed.Int26_6) float64 { return float64(v) / 64 }

// width is how long a line comes out.
func (p *page) width(text string) float64 {
	if !needsShaping(text) {
		return p.doc.GetStringWidth(text)
	}
	total := 0.0
	for _, r := range runs(text) {
		if !r.complex {
			total += p.doc.GetStringWidth(string(r.text))
			continue
		}
		shaped, unit := p.shape(r.text)
		total += points(shaped.Advance) * unit
	}
	return total
}

// draw fills the shapes of a run, beginning at x on the baseline, and returns where it ends.
func (p *page) draw(text []rune, x, baseline float64) float64 {
	shaped, unit := p.shape(text)
	face := p.face()
	atX, atY := p.doc.GetXY()
	drawn := false
	for _, g := range shaped.Glyphs {
		outline, ok := face.GlyphData(g.GlyphID).(font.GlyphOutline)
		if ok {
			left, base := x+points(g.XOffset)*unit, baseline-points(g.YOffset)*unit
			at := func(point ot.SegmentPoint) (float64, float64) {
				return left + float64(point.X)*unit, base - float64(point.Y)*unit
			}
			var fromX, fromY float64
			for _, s := range outline.Segments {
				switch s.Op {
				case ot.SegmentOpMoveTo:
					fromX, fromY = at(s.Args[0])
					p.doc.MoveTo(fromX, fromY)
				case ot.SegmentOpLineTo:
					fromX, fromY = at(s.Args[0])
					p.doc.LineTo(fromX, fromY)
				case ot.SegmentOpQuadTo:
					// The page knows curves of the third degree only: one that is the same curve.
					cx, cy := at(s.Args[0])
					toX, toY := at(s.Args[1])
					p.doc.CurveBezierCubicTo(fromX+(cx-fromX)*2/3, fromY+(cy-fromY)*2/3, toX+(cx-toX)*2/3, toY+(cy-toY)*2/3, toX, toY)
					fromX, fromY = toX, toY
				case ot.SegmentOpCubeTo:
					ax, ay := at(s.Args[0])
					bx, by := at(s.Args[1])
					fromX, fromY = at(s.Args[2])
					p.doc.CurveBezierCubicTo(ax, ay, bx, by, fromX, fromY)
				}
				drawn = true
			}
		}
		x += points(g.XAdvance) * unit
	}
	if drawn {
		p.doc.DrawPath("F")
	}
	// Drawing moves the place of writing, which is put back.
	p.doc.SetXY(atX, atY)
	return x
}

// cell writes one line in a box, as the library's CellFormat does: align is "L", "R" or "C".
func (p *page) cell(w, h float64, text, border string, ln int, align string) {
	if !needsShaping(text) {
		p.doc.CellFormat(w, h, text, border, ln, align, false, 0, "")
		return
	}
	x := p.doc.GetX()
	// The empty box breaks the page where one is due, draws the border and moves on.
	p.doc.CellFormat(w, h, "", border, ln, align, false, 0, "")
	y := p.doc.GetY()
	if ln > 0 {
		y -= h
	}
	margin := p.doc.GetCellMargin()
	switch align {
	case "R":
		x += w - margin - p.width(text)
	case "C":
		x += (w - p.width(text)) / 2
	default:
		x += margin
	}
	_, em := p.doc.GetFontSize()
	baseline := y + h/2 + 0.3*em
	for _, r := range runs(text) {
		if r.complex {
			x = p.draw(r.text, x, baseline)
			continue
		}
		p.doc.Text(x, baseline, string(r.text))
		x += p.doc.GetStringWidth(string(r.text))
	}
}

// lines breaks text into what fits a box of this width: between words where it can.
func (p *page) lines(text string, w float64) []string {
	if !needsShaping(text) {
		return p.doc.SplitText(text, w)
	}
	room := w - 2*p.doc.GetCellMargin()
	var out []string
	for _, paragraph := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		line := ""
		for _, word := range strings.Fields(paragraph) {
			longer := strings.TrimPrefix(line+" "+word, " ")
			if p.width(longer) <= room {
				line = longer
				continue
			}
			if line != "" {
				out = append(out, line)
			}
			line = ""
			// A word longer than the line is cut between its syllables.
			for _, part := range clusters(word) {
				if line != "" && p.width(line+part) > room {
					out, line = append(out, line), ""
				}
				line += part
			}
		}
		out = append(out, line)
	}
	return out
}

// clusters cuts a word where it may be cut: not before a sign that belongs to the letter before it, nor after the sign
// that joins a letter to the next.
func clusters(word string) []string {
	var out []string
	var last rune
	for _, r := range word {
		if len(out) > 0 && (unicode.In(r, unicode.M) || joiner(r) || last == virama || joiner(last)) {
			out[len(out)-1] += string(r)
		} else {
			out = append(out, string(r))
		}
		last = r
	}
	return out
}

// paragraph writes text over as many lines as it needs, as the library's MultiCell does, and returns to the margin.
func (p *page) paragraph(w, h float64, text string) {
	if !needsShaping(text) {
		p.doc.MultiCell(w, h, text, "", "L", false)
		return
	}
	x := p.doc.GetX()
	for _, line := range p.lines(text, w) {
		p.doc.SetX(x)
		p.cell(w, h, line, "", 2, "L")
	}
	left, _, _, _ := p.doc.GetMargins()
	p.doc.SetX(left)
}
