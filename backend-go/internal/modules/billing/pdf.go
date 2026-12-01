package billing

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"

	"starterkit/internal/modules/notifications"
)

// The page, in millimetres: A4 with a margin.
const (
	pageWidth = 210.0
	margin    = 18.0
	width     = pageWidth - 2*margin
	line      = 5.2
)

var standing = map[InvoiceStatus]string{
	Draft: "Draft", Pending: "Unpaid", PartiallyPaid: "Partly paid", Paid: "Paid", Refunded: "Refunded", Void: "Cancelled",
}

// Words is the language a document is written in.
type Words struct {
	Language string
	// Say puts one of the document's own words into that language.
	Say func(string) string
}

// sheet is a document being written: an invoice or a credit note, which are laid out alike.
type sheet struct {
	doc    *fpdf.Fpdf
	out    *page
	say    func(string) string
	day    func(time.Time) string
	number string
}

func newSheet(words Words, title, number string, from Party) (*sheet, error) {
	say := words.Say
	if say == nil {
		say = func(text string) string { return text }
	}
	doc := fpdf.New("P", "mm", "A4", "")
	doc.AddUTF8FontFromBytes("go", "", goregular.TTF)
	doc.AddUTF8FontFromBytes("go", "B", gobold.TTF)
	doc.SetMargins(margin, margin, margin)
	doc.SetAutoPageBreak(true, margin+8)
	out, err := newPage(doc)
	if err != nil {
		return nil, fmt.Errorf("read the fonts: %w", err)
	}
	if number == "" {
		number = say("Draft")
	}
	doc.SetTitle(say(title)+" "+number, true)
	doc.SetAuthor(from.Name, true)
	doc.SetFooterFunc(func() {
		doc.SetY(-14)
		out.font("", 8, true)
		out.cell(width, line, fmt.Sprintf("%s · %s %d", number, say("page"), doc.PageNo()), "", 0, "C")
	})
	doc.AddPage()
	return &sheet{
		doc: doc, out: out, say: say, number: number,
		day: func(t time.Time) string { return notifications.SpellDay(words.Language, t) },
	}, nil
}

// top writes who the document is from, what it is, its facts and whom it is to.
func (s *sheet) top(heading string, facts [][2]string, from, to Party, otherwise string) {
	doc, out, say := s.doc, s.out, s.say
	top := doc.GetY()
	out.font("B", 15, false)
	out.paragraph(width*0.5, 7, blank(from.Name, say("Seller")))
	out.font("", 9, true)
	for _, text := range []string{from.Address, prefixed(say("Tax ID")+": ", from.TaxID)} {
		if text != "" {
			out.paragraph(width*0.5, line, text)
		}
	}
	below := doc.GetY()
	doc.SetXY(margin+width*0.5, top)
	out.font("B", 22, false)
	out.cell(width*0.5, 10, say(heading), "", 2, "R")
	out.font("", 10, false)
	for _, fact := range facts {
		doc.SetX(margin + width*0.5)
		out.cell(width*0.5, line, say(fact[0])+": "+fact[1], "", 2, "R")
	}
	doc.SetXY(margin, max(below, doc.GetY())+8)

	out.font("B", 9, true)
	out.cell(width, line, say("BILLED TO"), "", 2, "L")
	out.font("B", 11, false)
	out.paragraph(width, 6, blank(to.Name, otherwise))
	out.font("", 10, false)
	for _, text := range []string{to.Contact, to.Email, to.Address, prefixed(say("Tax ID")+": ", to.TaxID)} {
		if text != "" {
			out.paragraph(width, line, text)
		}
	}
	doc.Ln(7)
}

// table writes the lines of a document, with a heading on each page they run to.
func (s *sheet) table(items []Item, currency string) {
	doc, out, say := s.doc, s.out, s.say
	columns := []float64{width - 18 - 36 - 36, 18, 36, 36}
	head := func() {
		out.font("B", 9, true)
		for i, title := range []string{"Description", "Qty", "Unit price", "Amount"} {
			align := "R"
			if i == 0 {
				align = "L"
			}
			out.cell(columns[i], 7, say(title), "B", 0, align)
		}
		doc.Ln(8.5)
		out.font("", 10, false)
	}
	head()
	_, height := doc.GetPageSize()
	for _, item := range items {
		rows := out.lines(item.Description, columns[0]-2)
		// A line is not cut across two pages.
		if doc.GetY()+float64(len(rows))*line > height-margin-14 {
			doc.AddPage()
			head()
		}
		y := doc.GetY()
		out.paragraph(columns[0], line, item.Description)
		next := doc.GetY()
		doc.SetXY(margin+columns[0], y)
		out.cell(columns[1], line, fmt.Sprint(item.Quantity), "", 0, "R")
		out.cell(columns[2], line, Format(item.UnitMinor, currency), "", 0, "R")
		out.cell(columns[3], line, Format(item.AmountMinor, currency), "", 0, "R")
		doc.SetXY(margin, next+1.8)
	}
	doc.Line(margin, doc.GetY(), margin+width, doc.GetY())
	doc.Ln(3)
	// The sums are kept together.
	if doc.GetY() > height-margin-62 {
		doc.AddPage()
	}
}

// sum writes one of the figures under the lines.
func (s *sheet) sum(label, currency string, amount int64, strong bool) {
	style := ""
	if strong {
		style = "B"
	}
	s.out.font(style, 10, false)
	s.doc.SetX(margin + width - 112)
	s.out.cell(70, 6, label, "", 0, "R")
	s.out.cell(42, 6, Format(amount, currency), "", 1, "R")
}

// taxes writes the tax: part by part where it has parts.
func (s *sheet) taxes(label string, rate int, amount int64, parts []TaxLine, currency string) {
	for _, part := range parts {
		s.sum(fmt.Sprintf("%s %s%%", part.Label, percent(part.RateBps)), currency, part.Minor, false)
	}
	if len(parts) == 0 && amount > 0 {
		s.sum(fmt.Sprintf("%s %s%%", blank(label, s.say("Tax")), percent(rate)), currency, amount, false)
	}
}

// note writes words under a small heading, if there are any.
func (s *sheet) note(heading, text string) {
	if text == "" {
		return
	}
	s.doc.Ln(8)
	s.out.font("B", 9, true)
	s.out.cell(width, line, s.say(heading), "", 2, "L")
	s.out.font("", 10, false)
	s.out.paragraph(width, line, text)
}

func (s *sheet) bytes() ([]byte, error) {
	var written bytes.Buffer
	if err := s.doc.Output(&written); err != nil {
		return nil, fmt.Errorf("write %s: %w", s.number, err)
	}
	return written.Bytes(), nil
}

// taxFacts are what GST has a document say beside its number and day.
func taxFacts(facts [][2]string, place, code string) [][2]string {
	if place != "" {
		facts = append(facts, [2]string{"Place of supply", place})
	}
	if code != "" {
		facts = append(facts, [2]string{"SAC", code})
	}
	return facts
}

// PDF writes an invoice as a document to keep, with its own words in the reader's language and everything the invoice
// holds as it was written. Amounts are written with their currency's code.
//
// The fonts are part of the program: the Go fonts cover Latin, Greek and Cyrillic, and Noto Sans covers Devanagari. A
// letter they lack, in a team's name for instance, is written as "?": another script needs another font here.
func PDF(invoice Detail, today time.Time, words Words) ([]byte, error) {
	invoice = writable(invoice)
	s, err := newSheet(words, "Invoice", number(invoice.Invoice), invoice.BilledFrom)
	if err != nil {
		return nil, err
	}
	say := s.say
	facts := [][2]string{{"Number", s.number}, {"Status", say(standing[invoice.Status])}}
	if invoice.Overdue(today) {
		facts[1][1] += ", " + say("overdue")
	}
	if invoice.IssuedAt != nil {
		facts = append(facts, [2]string{"Issued", s.day(invoice.IssuedAt.UTC())})
	}
	if invoice.DueOn != nil {
		facts = append(facts, [2]string{"Due", s.day(*invoice.DueOn)})
	}
	s.top("INVOICE", taxFacts(facts, invoice.PlaceOfSupply, invoice.TaxCode), invoice.BilledFrom, invoice.BilledTo, invoice.TeamName)
	currency := invoice.Currency
	s.table(invoice.Items, currency)

	s.sum(say("Subtotal"), currency, invoice.SubtotalMinor, false)
	if invoice.DiscountMinor > 0 {
		s.sum(say("Discount")+" ("+invoice.DiscountLabel+")", currency, -invoice.DiscountMinor, false)
	}
	s.taxes(invoice.TaxLabel, invoice.TaxRateBps, invoice.TaxMinor, invoice.TaxLines, currency)
	s.sum(say("Total"), currency, invoice.TotalMinor, true)
	if invoice.PaidMinor > 0 {
		s.sum(say("Paid"), currency, invoice.PaidMinor, false)
	}
	if invoice.CreditedMinor > 0 {
		s.sum(say("Credit"), currency, invoice.CreditedMinor, false)
	}
	if invoice.RefundedMinor > 0 {
		s.sum(say("Refunded"), currency, invoice.RefundedMinor, false)
	}
	if invoice.Number != nil && invoice.Status != Void {
		s.sum(say("Balance due"), currency, invoice.Outstanding(), true)
	}
	s.note("TAX", invoice.TaxNote)
	s.note("NOTES", invoice.Notes)
	return s.bytes()
}

// CreditNotePDF writes a credit note as a document to keep.
func CreditNotePDF(note CreditNote, words Words) ([]byte, error) {
	clean(&note.BilledTo)
	clean(&note.BilledFrom)
	note.TaxLabel, note.Reason, note.PlaceOfSupply = printable(note.TaxLabel), printable(note.Reason), printable(note.PlaceOfSupply)
	s, err := newSheet(words, "Credit note", note.Number, note.BilledFrom)
	if err != nil {
		return nil, err
	}
	say := s.say
	facts := [][2]string{{"Number", note.Number}, {"Issued", s.day(note.IssuedAt.UTC())}, {"Invoice", note.InvoiceNumber}}
	s.top("CREDIT NOTE", taxFacts(facts, note.PlaceOfSupply, note.TaxCode), note.BilledFrom, note.BilledTo, "")
	currency := note.Currency
	s.table([]Item{{Description: note.Reason, Quantity: 1, UnitMinor: note.SubtotalMinor, AmountMinor: note.SubtotalMinor}}, currency)
	s.sum(say("Subtotal"), currency, note.SubtotalMinor, false)
	s.taxes(note.TaxLabel, note.TaxRateBps, note.TaxMinor, note.TaxLines, currency)
	s.sum(say("Total"), currency, note.TotalMinor, true)
	if note.ForgivenMinor > 0 {
		s.sum(say("No longer owed"), currency, note.ForgivenMinor, false)
	}
	if note.BalanceMinor > 0 {
		s.sum(say("Kept as credit"), currency, note.BalanceMinor, false)
	}
	return s.bytes()
}

var letters = sync.OnceValues(func() (*sfnt.Font, error) { return sfnt.Parse(goregular.TTF) })

// printable replaces what the font cannot draw. Without this, one such character would stop the whole document.
func printable(text string) string {
	face, err := letters()
	var buffer sfnt.Buffer
	shaped, shapedErr := devanagariFont()
	var last rune
	return strings.Map(func(r rune) rune {
		before := last
		last = r
		switch {
		case r == '\n':
			return r
		case unicode.IsSpace(r):
			return ' '
		case shapedErr == nil && devanagari(r):
			if _, has := shaped.regular.NominalGlyph(r); has {
				return r
			}
			return '?'
		case joiner(r) && devanagari(before):
			return r
		case err != nil || r > 0xffff:
			return '?'
		}
		if glyph, missing := face.GlyphIndex(&buffer, r); missing != nil || glyph == 0 {
			return '?'
		}
		return r
	}, text)
}

// clean makes every word of a party printable.
func clean(party *Party) {
	for _, text := range []*string{&party.Name, &party.Contact, &party.Email, &party.Address, &party.TaxID} {
		*text = printable(*text)
	}
}

// writable returns the invoice with every word anyone typed made printable.
func writable(invoice Detail) Detail {
	clean(&invoice.BilledTo)
	clean(&invoice.BilledFrom)
	invoice.PlaceOfSupply, invoice.TaxNote = printable(invoice.PlaceOfSupply), printable(invoice.TaxNote)
	invoice.TeamName, invoice.TaxLabel, invoice.Notes = printable(invoice.TeamName), printable(invoice.TaxLabel), printable(invoice.Notes)
	invoice.DiscountLabel = printable(invoice.DiscountLabel)
	items := make([]Item, len(invoice.Items))
	for i, item := range invoice.Items {
		item.Description = printable(item.Description)
		items[i] = item
	}
	invoice.Items = items
	return invoice
}

func blank(text, otherwise string) string {
	if text == "" {
		return otherwise
	}
	return text
}

func prefixed(prefix, text string) string {
	if text == "" {
		return ""
	}
	return prefix + text
}

// percent writes a rate in hundredths of a percent: 1850 is "18.5".
func percent(bps int) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%02d", bps/100, bps%100), "0"), ".")
}
