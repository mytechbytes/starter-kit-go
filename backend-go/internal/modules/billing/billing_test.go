package billing

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestAmountsAsPeopleReadThem(t *testing.T) {
	for _, c := range []struct {
		minor int64
		code  string
		want  string
	}{
		{0, "USD", "USD 0.00"}, {5, "USD", "USD 0.05"}, {123450, "USD", "USD 1,234.50"}, {100000000, "INR", "INR 1,000,000.00"},
		{-250, "EUR", "EUR -2.50"}, {1500, "JPY", "JPY 1,500"}, {1500, "KWD", "KWD 1.500"}, {7, "BHD", "BHD 0.007"},
		{MaxAmount, "USD", "USD 10,000,000,000.00"},
	} {
		if got := Format(c.minor, c.code); got != c.want {
			t.Errorf("Format(%d, %s) = %q, want %q", c.minor, c.code, got, c.want)
		}
	}
}

func TestTaxRoundsHalvesUp(t *testing.T) {
	for _, c := range []struct {
		subtotal int64
		bps      int
		want     int64
	}{
		{10000, 1800, 1800}, {1, 5000, 1}, {1, 4999, 0}, {333, 750, 25}, {999, 0, 0}, {MaxAmount, 10000, MaxAmount},
	} {
		if got := Tax(c.subtotal, c.bps); got != c.want {
			t.Errorf("Tax(%d, %d) = %d, want %d", c.subtotal, c.bps, got, c.want)
		}
	}
}

func on(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestPeriodsKeepTheirDay(t *testing.T) {
	// Month by month from the end of January, through February and back.
	began, start := on("2027-01-31"), on("2027-01-31")
	var got []string
	for range 5 {
		start = *periodEnd(Monthly, began, start)
		got = append(got, start.Format(time.DateOnly))
	}
	if want := "2027-02-28 2027-03-31 2027-04-30 2027-05-31 2027-06-30"; strings.Join(got, " ") != want {
		t.Errorf("months: %v", got)
	}
	leap := on("2028-02-29")
	next := *periodEnd(Yearly, leap, leap)
	for range 3 {
		next = *periodEnd(Yearly, leap, next)
	}
	if next != on("2032-02-29") {
		t.Errorf("four years from a leap day: %v", next)
	}
	if end := periodEnd(Once, began, began); end != nil {
		t.Errorf("a plan paid once ends: %v", end)
	}
}

func TestStanding(t *testing.T) {
	for _, c := range []struct {
		total, paid, refunded int64
		want                  InvoiceStatus
	}{
		{100, 0, 0, Pending}, {100, 40, 0, PartiallyPaid}, {100, 40, 40, PartiallyPaid}, {100, 100, 0, Paid},
		{100, 100, 99, Paid}, {100, 100, 100, Refunded},
	} {
		if got := StandingOf(c.total, c.paid, c.refunded, 0); got != c.want {
			t.Errorf("StandingOf(%d, %d, %d) = %s, want %s", c.total, c.paid, c.refunded, got, c.want)
		}
	}
}

// Whatever is written on an invoice, a document comes of it: long, in other alphabets, in letters the fonts lack.
func TestPDFOfAnAwkwardInvoice(t *testing.T) {
	number, due, issued := "INV-2027-000001", on("2027-01-31"), on("2027-01-01")
	long := strings.Repeat("A long description of work done ", 6)
	detail := Detail{Invoice: Invoice{
		Number: &number, Status: Pending, Currency: "INR", SubtotalMinor: 100, TaxLabel: "GST", TaxRateBps: 1800, TaxMinor: 18,
		TotalMinor: 118, IssuedAt: &issued, DueOn: &due,
		BilledTo:   Party{Name: "Ünïcode Ltd — Ελληνικά Кириллица", Contact: "李 雷", Email: "a@example.com"},
		BilledFrom: Party{Name: "Seller 😀", Address: strings.Repeat("Line\n", 20), TaxID: "X"},
		Notes:      strings.Repeat("note ", 190),
	}}
	for range 100 {
		detail.Items = append(detail.Items, Item{Description: long, Quantity: 1, UnitMinor: 1, AmountMinor: 1})
	}
	data, err := PDF(detail, on("2027-03-01"), Words{Language: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || bytes.Count(data, []byte("/Type /Page\n")) < 3 {
		t.Errorf("%d bytes, %d pages", len(data), bytes.Count(data, []byte("/Type /Page\n")))
	}
	if detail.BilledTo.Contact != "李 雷" || detail.Items[0].Description != long {
		t.Error("the invoice given was changed")
	}
}

func TestPrintable(t *testing.T) {
	for in, want := range map[string]string{
		"Ünïcode Ελ Кир €£¥": "Ünïcode Ελ Кир €£¥", "a\tb\r\nc": "a b \nc", "李 😀": "? ?", "": "",
	} {
		if got := printable(in); got != want {
			t.Errorf("printable(%q) = %q, want %q", in, got, want)
		}
	}
}
